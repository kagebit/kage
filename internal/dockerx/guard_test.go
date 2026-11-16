package dockerx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"
)

// fakeDaemon answers the few Docker API calls the guard makes.
func fakeDaemon(t *testing.T) (*Client, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("Api-Version", "1.47")
			fmt.Fprint(w, "OK")
		case strings.HasSuffix(r.URL.Path, "/events"):
			if !strings.Contains(r.URL.RawQuery, "start") {
				t.Errorf("events must be filtered to container starts: %s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			enc := json.NewEncoder(w)
			_ = enc.Encode(map[string]any{"Type": "container", "Action": "start", "Actor": map[string]any{"ID": "c1"}})
			_ = enc.Encode(map[string]any{"Type": "container", "Action": "die", "Actor": map[string]any{"ID": "c0"}})
			_ = enc.Encode(map[string]any{"Type": "container", "Action": "start", "Actor": map[string]any{"ID": "c2"}})
		case strings.HasSuffix(r.URL.Path, "/containers/c1/json"), strings.HasSuffix(r.URL.Path, "/containers/c2/json"):
			c := inspect()
			c.Image = "sha256:clean"
			if strings.Contains(r.URL.Path, "/c2/") {
				c.Image = "sha256:liar"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(c)
		case strings.HasSuffix(r.URL.Path, "/images/sha256:clean/json"):
			_, _ = fmt.Fprint(w, `{"Id":"sha256:clean","Config":{"Labels":{"maintainer":"x"}}}`)
		case strings.HasSuffix(r.URL.Path, "/images/sha256:liar/json"):
			_, _ = fmt.Fprint(w, `{"Id":"sha256:liar","Config":{"Labels":{"com.docker.compose.project.config_files":"/srv/homelab/docker-compose.yml","com.docker.compose.service":"db"}}}`)
		case strings.HasSuffix(r.URL.Path, "/containers/c1/stop"):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	api, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	return &Client{api: api}, &seen
}

func TestStartsStreamsOnlyStartEvents(t *testing.T) {
	c, _ := fakeDaemon(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ids, errs := c.Starts(ctx)
	var got []string
	for id := range ids {
		got = append(got, id)
	}
	if err := <-errs; err != nil {
		t.Fatalf("stream end is not an error: %v", err)
	}
	if strings.Join(got, ",") != "c1,c2" {
		t.Fatalf("got %v", got)
	}
}

func TestInspectAndStop(t *testing.T) {
	c, seen := fakeDaemon(t)
	ctx := context.Background()
	svc, err := c.Inspect(ctx, "c1")
	if err != nil || svc.Name != "db" || svc.ComposeFile != "/srv/homelab/docker-compose.yml" {
		t.Fatalf("%+v %v", svc, err)
	}
	if err := c.Stop(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if last := (*seen)[len(*seen)-1]; !strings.HasPrefix(last, "POST ") || !strings.HasSuffix(last, "/containers/c1/stop") {
		t.Fatalf("stop call: %v", *seen)
	}
	if _, err := c.Inspect(ctx, "missing"); err == nil {
		t.Fatal("expected an error for a missing container")
	}
}

func TestComposeLabelsThatComeFromTheImageAreNotTrusted(t *testing.T) {
	c, _ := fakeDaemon(t)
	svc, err := c.Inspect(context.Background(), "c2")
	if err != nil {
		t.Fatal(err)
	}
	if svc.ComposeFile != "" {
		t.Fatalf("an image claimed a compose file: %q", svc.ComposeFile)
	}
}
