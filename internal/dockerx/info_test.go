package dockerx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/client"
)

func infoDaemon(t *testing.T, info string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.45")
		if strings.HasSuffix(r.URL.Path, "/info") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(info))
		}
	}))
	t.Cleanup(srv.Close)
	api, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.45"))
	if err != nil {
		t.Fatal(err)
	}
	return &Client{api: api}
}

func TestFirewallBackendComesFromDockerInfo(t *testing.T) {
	c := infoDaemon(t, `{"FirewallBackend":{"Driver":"nftables"}}`)
	defer c.Close()
	if got := c.FirewallBackend(context.Background()); got != "nftables" {
		t.Fatalf("got %q", got)
	}
}

func TestFirewallBackendIsEmptyOnOlderDocker(t *testing.T) {
	c := infoDaemon(t, `{"ServerVersion":"26.1.5"}`) // FirewallBackend exists from Docker 28.1
	defer c.Close()
	if got := c.FirewallBackend(context.Background()); got != "" {
		t.Fatalf("got %q", got)
	}
}
