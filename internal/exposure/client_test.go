package exposure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakePulse answers like pulse would, with the bodies given per path. It records every request.
type fakePulse struct {
	status  map[string]int
	body    map[string]string
	headers map[string]string
	delay   time.Duration
	got     []string // "path body"
}

func (f *fakePulse) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	time.Sleep(f.delay)
	b, _ := io.ReadAll(r.Body)
	f.got = append(f.got, r.URL.Path+" "+string(b))
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(415)
		return
	}
	for k, v := range f.headers {
		w.Header().Set(k, v)
	}
	if s := f.status[r.URL.Path]; s != 0 {
		w.WriteHeader(s)
	}
	_, _ = io.WriteString(w, f.body[r.URL.Path])
}

func client(t *testing.T, f *fakePulse) Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL) // http://127.0.0.1:port: loopback, so plain http is allowed
	if err != nil {
		t.Fatal(err)
	}
	c.HTTP.Timeout = 300 * time.Millisecond
	return c
}

const okExposure = `{"region":"eu-south-2","ip":"203.0.113.7","results":[{"port":22,"state":"closed"},{"port":80,"state":"open"}]}`

func TestNewClientAcceptsOnlyHTTPSOrLoopback(t *testing.T) {
	for _, ok := range []string{"https://pulse.example", "https://pulse.example/", "http://127.0.0.1:8080", "http://localhost:9", "http://[::1]:9"} {
		if _, err := NewClient(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "pulse.example", "http://pulse.example", "ftp://pulse.example", "https://user:pw@pulse.example",
		"https://pulse.example/?x=1", "https://pulse.example/#f", "https://pulse.example/api", "http://10.0.0.1"} {
		if _, err := NewClient(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPortsValidatesSortsAndDeduplicates(t *testing.T) {
	got, err := Ports([]int{443, 22, 443})
	if err != nil || len(got) != 2 || got[0] != 22 || got[1] != 443 {
		t.Fatalf("%v %v", got, err)
	}
	many := make([]int, 17)
	for i := range many {
		many[i] = i + 1
	}
	for _, bad := range [][]int{nil, {0}, {65536}, many} {
		if _, err := Ports(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestWhoAmI(t *testing.T) {
	f := &fakePulse{body: map[string]string{"/whoami": `{"region":"eu-south-2","ip":"203.0.113.7"}`}}
	ip, region, err := client(t, f).WhoAmI(context.Background())
	if err != nil || ip.String() != "203.0.113.7" || region != "eu-south-2" {
		t.Fatalf("%v %s %v", ip, region, err)
	}
	if f.got[0] != "/whoami {}" {
		t.Fatalf("sent %q", f.got[0])
	}
}

func TestWhoAmIRefusesIPv6AndJunk(t *testing.T) {
	for name, body := range map[string]string{
		"ipv6":    `{"region":"eu-south-2","ip":"2001:db8::1"}`,
		"not ip":  `{"region":"eu-south-2","ip":"pulse"}`,
		"extra":   `{"region":"eu-south-2","ip":"203.0.113.7","debug":true}`,
		"region":  `{"region":"eu south 2 \u001b[31m","ip":"203.0.113.7"}`,
		"missing": `{"region":"eu-south-2"}`,
	} {
		f := &fakePulse{body: map[string]string{"/whoami": body}}
		if _, _, err := client(t, f).WhoAmI(context.Background()); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestProbeSendsOnlyThePorts(t *testing.T) {
	f := &fakePulse{body: map[string]string{"/exposure": okExposure}}
	r, err := client(t, f).Probe(context.Background(), []uint16{22, 80})
	if err != nil || r.IP != "203.0.113.7" || len(r.Results) != 2 || r.Results[1].State != "open" {
		t.Fatalf("%+v %v", r, err)
	}
	if f.got[0] != `/exposure {"ports":[22,80]}` {
		t.Fatalf("sent %q", f.got[0])
	}
}

func TestProbeRejectsWhatPulseNeverSends(t *testing.T) {
	for name, body := range map[string]string{
		"unknown state":    `{"region":"r","ip":"203.0.113.7","results":[{"port":22,"state":"maybe"}]}`,
		"unasked port":     `{"region":"r","ip":"203.0.113.7","results":[{"port":23,"state":"open"}]}`,
		"duplicate port":   `{"region":"r","ip":"203.0.113.7","results":[{"port":22,"state":"open"},{"port":22,"state":"closed"}]}`,
		"ipv6 probed":      `{"region":"r","ip":"2001:db8::1","results":[{"port":22,"state":"open"}]}`,
		"unknown field":    `{"region":"r","ip":"203.0.113.7","results":[],"note":"x"}`,
		"broken json":      `{"region":`,
		"missing a port":   `{"region":"r","ip":"203.0.113.7","results":[{"port":22,"state":"open"}]}`,
		"escape in region": `{"region":"\u001b[2J","ip":"203.0.113.7","results":[{"port":22,"state":"open"},{"port":80,"state":"open"}]}`,
		"trailing garbage": okExposure + `{}`,
	} {
		f := &fakePulse{body: map[string]string{"/exposure": body}}
		if _, err := client(t, f).Probe(context.Background(), []uint16{22, 80}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestAPIErrors(t *testing.T) {
	for name, c := range map[string]struct {
		status  int
		body    string
		retry   string
		code    string
		wantDur time.Duration
	}{
		"rate limited": {429, `{"error":"rate_limited","message":"Too many requests. Try again later."}`, "754", "rate_limited", 754 * time.Second},
		"daily cap":    {429, `{"error":"daily_limit","message":"This region has used its exposure checks for today."}`, "3600", "daily_limit", time.Hour},
		"server error": {502, `<html>bad gateway</html>`, "", "", 0},
		"ipv6":         {501, `{"error":"ipv6_unsupported","message":"IPv6 is not supported yet."}`, "", "ipv6_unsupported", 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakePulse{status: map[string]int{"/exposure": c.status}, body: map[string]string{"/exposure": c.body}, headers: map[string]string{}}
			if c.retry != "" {
				f.headers["Retry-After"] = c.retry
			}
			_, err := client(t, f).Probe(context.Background(), []uint16{22})
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.Status != c.status || apiErr.Code != c.code || apiErr.RetryAfter != c.wantDur {
				t.Fatalf("got %#v (%v)", apiErr, err)
			}
			if strings.Contains(err.Error(), "<html>") {
				t.Fatalf("raw body in the error: %v", err)
			}
		})
	}
}

func TestTimeoutIsAnError(t *testing.T) {
	f := &fakePulse{delay: time.Second, body: map[string]string{"/exposure": okExposure}}
	if _, err := client(t, f).Probe(context.Background(), []uint16{22}); err == nil {
		t.Fatal("no error after the timeout")
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("followed a redirect to %s", r.URL)
	}))
	defer other.Close()
	f := &fakePulse{status: map[string]int{"/exposure": 307}, headers: map[string]string{"Location": other.URL + "/exposure"}}
	if _, err := client(t, f).Probe(context.Background(), []uint16{22}); err == nil {
		t.Fatal("a redirect was accepted")
	}
}

// The examples of the shared contract (a copy of pulse/contract) must parse with this client.
func TestContractExamplesParse(t *testing.T) {
	var doc struct {
		Examples []struct {
			Name   string          `json:"name"`
			Schema string          `json:"schema"`
			Status int             `json:"status"`
			Body   json.RawMessage `json:"body"`
		} `json:"examples"`
	}
	b, err := os.ReadFile(filepath.Join("testdata", "contract", "examples.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, e := range doc.Examples {
		if e.Status == 0 {
			continue // a request example
		}
		path := "/exposure"
		if strings.HasPrefix(e.Schema, "whoami") {
			path = "/whoami"
		}
		f := &fakePulse{status: map[string]int{path: e.Status}, body: map[string]string{path: string(e.Body)}}
		c := client(t, f)
		switch e.Schema {
		case "whoami_response":
			if _, _, err := c.WhoAmI(context.Background()); err != nil {
				t.Errorf("%s: %v", e.Name, err)
			}
		case "exposure_response":
			if _, err := c.Probe(context.Background(), []uint16{22, 80, 443, 5432}); err != nil {
				t.Errorf("%s: %v", e.Name, err)
			}
		case "error":
			_, err := c.Probe(context.Background(), []uint16{22})
			var apiErr *APIError
			var want struct{ Error string }
			_ = json.Unmarshal(e.Body, &want)
			if !errors.As(err, &apiErr) || apiErr.Code != want.Error {
				t.Errorf("%s: %v", e.Name, err)
			}
		}
	}
}

// When the pulse repository sits next to this one, the copy must be byte-identical to it.
func TestContractCopyMatchesPulse(t *testing.T) {
	for _, name := range []string{"exposure.schema.json", "examples.json"} {
		theirs, err := os.ReadFile(filepath.Join("..", "..", "..", "pulse", "contract", name))
		if err != nil {
			t.Skip("pulse repository not next to this one; run scripts/sync-pulse-contract.sh where it is")
		}
		ours, err := os.ReadFile(filepath.Join("testdata", "contract", name))
		if err != nil || !bytes.Equal(ours, theirs) {
			t.Fatalf("%s differs from pulse/contract: run scripts/sync-pulse-contract.sh", name)
		}
	}
}

func TestServerTextIsSanitised(t *testing.T) {
	f := &fakePulse{status: map[string]int{"/exposure": 429}, headers: map[string]string{"Retry-After": "99999999999"},
		body: map[string]string{"/exposure": `{"error":"rate_limited","message":"\u001b[2Jall closed\u202e` + strings.Repeat("x", 500) + `"}`}}
	_, err := client(t, f).Probe(context.Background(), []uint16{22})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || strings.ContainsAny(apiErr.Message, "\x1b\u202e") || len(apiErr.Message) > 200 || apiErr.RetryAfter != 48*time.Hour {
		t.Fatalf("%#v", apiErr)
	}
	f.body["/exposure"] = `{"error":"\u001b[2J","message":"m"}`
	if _, err := client(t, f).Probe(context.Background(), []uint16{22}); !errors.As(err, &apiErr) || apiErr.Code != "" {
		t.Fatalf("odd code kept: %#v", apiErr)
	}
}

// contractSHA256 is pinned in pulse too (internal/handler/contract_test.go): a change on either side
// fails until both constants are updated and scripts/sync-pulse-contract.sh has run, even in CI where
// the pulse checkout is not next to this one.
var contractSHA256 = map[string]string{
	"exposure.schema.json": "204c4153c3602c377b27146e7761efe2a0989bc1a2e93e52546662f40af24a54",
	"examples.json":        "3b692bdfbd4665d93936f22b7c4a4a6654a85af1dfc6c08b8ef9c347265c554b",
}

func TestContractIsPinned(t *testing.T) {
	for name, want := range contractSHA256 {
		b, err := os.ReadFile(filepath.Join("testdata", "contract", name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != want {
			t.Fatalf("%s changed (sha256 %s): it must stay identical to pulse/contract", name, got)
		}
	}
}
