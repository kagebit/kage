//go:build integration

// Integration tests against the real Docker daemon: go test -tags integration ./...
// They create their own containers only, each labelled kage.test=<test>-<random>, and
// remove only containers that carry that label. Skipped when no daemon answers.
package dockerx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/rules"
	"github.com/kagebit/kage/internal/scan"
)

const (
	testImage = "busybox:1.37.0" // its httpd applet serves the published port
	testLabel = "kage.test"
)

var noDaemon error

func TestMain(m *testing.M) {
	c, err := New()
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = c.Ping(ctx)
		cancel()
	}
	if err != nil {
		noDaemon = err
		os.Exit(m.Run())
	}
	sweep(c) // leftovers of a run that was killed
	code := m.Run()
	sweep(c)
	c.Close()
	os.Exit(code)
}

// sweep removes every container labelled kage.test, and nothing else.
func sweep(c *Client) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	list, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", testLabel)})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sweep:", err)
		return
	}
	for _, item := range list.Items {
		if _, ok := item.Labels[testLabel]; !ok {
			continue // belt and braces: never touch a container the filter let through by mistake
		}
		_, _ = c.api.ContainerRemove(ctx, item.ID, client.ContainerRemoveOptions{Force: true})
	}
}

func daemon(t *testing.T) *Client {
	t.Helper()
	if noDaemon != nil {
		t.Skipf("no Docker daemon: %v", noDaemon)
	}
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func random() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// serve starts busybox httpd publishing container port 8080 on hostIP and a port Docker
// picks. The container is removed when the test ends, even if it fails half-way.
func serve(t *testing.T, c *Client, hostIP string) (id, name string) {
	t.Helper()
	ctx := context.Background()
	tag := t.Name() + "-" + random()
	name = "kage-test-" + strings.ToLower(strings.NewReplacer("/", "-", "_", "-").Replace(tag))
	port := network.MustParsePort("8080/tcp")
	created, err := c.api.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: testImage,
			// An empty directory: even while published, the server has nothing to hand out.
			Cmd:          []string{"sh", "-c", "mkdir -p /tmp/empty && exec httpd -f -p 8080 -h /tmp/empty"},
			ExposedPorts: network.PortSet{port: {}},
			Labels:       map[string]string{testLabel: tag},
		},
		HostConfig: &container.HostConfig{
			PortBindings: network.PortMap{port: {{HostIP: netip.MustParseAddr(hostIP)}}},
		},
	})
	if err != nil {
		t.Fatalf("create (is %s pulled?): %v", testImage, err)
	}
	t.Cleanup(func() { remove(t, c, created.ID) })
	if _, err := c.api.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	return created.ID, name
}

// remove deletes a test container with a fresh context (the test's own may be gone by
// now); one already removed is fine.
func remove(t *testing.T, c *Client, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := c.api.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
		t.Errorf("remove %s: %v", id, err)
	}
}

// scanOwn runs a real live scan and keeps only the services of the given containers:
// whatever else runs on this machine is not the test's business.
func scanOwn(t *testing.T, c *Client, ids ...string) (all []model.Service, own []model.Service, findings []model.Finding) {
	t.Helper()
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	s := scan.Scanner{Rules: set, Docker: c, ReadFile: scan.ReadRegular, Now: time.Now}
	r, err := s.Live(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, svc := range r.Services {
		if slices.Contains(ids, svc.ContainerID) {
			own = append(own, svc)
			names = append(names, svc.Name)
		}
	}
	for _, f := range r.Findings {
		if slices.Contains(names, f.Service) {
			findings = append(findings, f)
		}
	}
	return r.Services, own, findings
}

func portFinding(findings []model.Finding) *model.Finding {
	for i, f := range findings {
		if f.Port != nil {
			return &findings[i]
		}
	}
	return nil
}

func TestPortOnEveryInterfaceIsReported(t *testing.T) {
	c := daemon(t)
	// Brief, deliberate exposure: this is the unsafe case, so the container serves an empty
	// directory on 0.0.0.0 only between its start and this scan (well under a second).
	id, name := serve(t, c, "0.0.0.0")
	_, own, findings := scanOwn(t, c, id)
	remove(t, c, id)
	if len(own) != 1 || len(own[0].Ports) == 0 || own[0].Ports[0].Exposure != model.ExposureAll {
		t.Fatalf("service not seen as open: %+v", own)
	}
	f := portFinding(findings)
	if f == nil || f.RuleID != "R4" || f.Service != name || f.Port.ContainerPort != 8080 || f.Port.HostPort == 0 {
		t.Fatalf("an open web port must be reported as R4 (R1 is for databases): %+v", findings)
	}
}

func TestPortOnLoopbackIsNotReported(t *testing.T) {
	c := daemon(t)
	id, _ := serve(t, c, "127.0.0.1")
	_, own, findings := scanOwn(t, c, id)
	if len(own) != 1 || len(own[0].Ports) != 1 || own[0].Ports[0].Exposure != model.ExposureLoopback {
		t.Fatalf("service not seen as loopback: %+v", own)
	}
	if f := portFinding(findings); f != nil {
		t.Fatalf("a loopback port is not an open door: %+v", f)
	}
	// The applet really serves: the port kage reports is the one that answers.
	url := fmt.Sprintf("http://127.0.0.1:%d/", own[0].Ports[0].HostPort)
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("busybox httpd did not answer on %s: %v", url, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestFilteringKeepsOnlyTheTestsContainers(t *testing.T) {
	c := daemon(t)
	open, _ := serve(t, c, "0.0.0.0")
	local, _ := serve(t, c, "127.0.0.1")
	all, own, findings := scanOwn(t, c, open, local)
	remove(t, c, open) // the 0.0.0.0 one is not kept a moment longer than the scan
	if len(own) != 2 {
		t.Fatalf("both test containers must be found, got %d of %d", len(own), len(all))
	}
	for _, svc := range own {
		if svc.ContainerID != open && svc.ContainerID != local {
			t.Fatalf("a container outside the test leaked in: %s", svc.Name)
		}
	}
	others := len(all) - len(own)
	t.Logf("%d other running container(s) on this machine were scanned and left out of the assertions", others)
	for _, f := range findings {
		if !strings.HasPrefix(f.Service, "kage-test-") {
			t.Fatalf("finding of a container outside the test: %s", f.Service)
		}
	}
}
