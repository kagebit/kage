// Package exposure is the client of pulse's /whoami and /exposure (contract: testdata/contract, a
// copy of pulse/contract). pulse connects from the internet to the caller's own IPv4 address; the
// request carries only the ports. The answer is advisory: a hostile endpoint could lie within the
// contract, so the endpoint in config.toml is the trust anchor. Server text is sanitised before printing.
//
// Tested with a fake pulse only: pulse is not deployed yet, so this has never run against it live.
package exposure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// MaxPorts is pulse's limit per request.
const MaxPorts = 16

// States pulse answers with.
var States = []string{"open", "closed", "filtered", "unreachable"}

// Result is one port as seen from the internet.
type Result struct {
	Port  uint16 `json:"port"`
	State string `json:"state"`
}

// Response is pulse's answer to /exposure, as the contract defines it.
type Response struct {
	Region  string   `json:"region"`
	IP      string   `json:"ip"`
	Results []Result `json:"results"`
}

// APIError is a non-200 answer. Code is pulse's error code, "" when the body was not pulse's.
type APIError struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("pulse answered HTTP %d", e.Status)
	}
	return fmt.Sprintf("pulse: %s (%s)", e.Message, e.Code)
}

// Client talks to one pulse region.
type Client struct {
	Base *url.URL
	HTTP *http.Client
}

// NewClient accepts https://host[:port][/] only; plain http only for loopback (local tests).
// No credentials, path, query or fragment: the URL lives in a config file others may read.
func NewClient(endpoint string) (Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return Client{}, fmt.Errorf("pulse endpoint must look like https://host, got %q", endpoint)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return Client{}, errors.New("pulse endpoint must use https (plain http only for localhost)")
		}
	default:
		return Client{}, errors.New("pulse endpoint must use https")
	}
	u.Path = ""
	return Client{Base: u, HTTP: &http.Client{
		Timeout: 20 * time.Second, // pulse gives each port 2 s and the Lambda 12 s
		// Never follow a redirect: the ports and the request would go to a host nobody configured.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// Ports validates a list for pulse: 1 to 16 ports in 1–65535, returned sorted without duplicates.
func Ports(in []int) ([]uint16, error) {
	out := make([]uint16, 0, len(in))
	for _, p := range in {
		if p < 1 || p > 65535 {
			return nil, fmt.Errorf("port %d is outside 1-65535", p)
		}
		out = append(out, uint16(p))
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) == 0 || len(out) > MaxPorts {
		return nil, fmt.Errorf("give 1 to %d ports, got %d", MaxPorts, len(out))
	}
	return out, nil
}

// WhoAmI returns the address pulse sees for this machine: the one /exposure would probe. IPv4 only.
func (c Client) WhoAmI(ctx context.Context) (netip.Addr, string, error) {
	var out struct {
		Region string `json:"region"`
		IP     string `json:"ip"`
	}
	if err := c.post(ctx, "/whoami", struct{}{}, &out); err != nil {
		return netip.Addr{}, "", err
	}
	if !validRegion(out.Region) {
		return netip.Addr{}, "", errors.New("pulse answered with an invalid region name")
	}
	ip, err := ipv4(out.IP)
	return ip, out.Region, err
}

// validRegion keeps server-supplied text that reaches the terminal to an AWS-style region name.
func validRegion(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	return strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

// printable strips control and format runes (terminal escapes) from server text and caps its length.
func printable(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= max {
			break
		}
		if !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Probe asks pulse to connect to ports of this machine's public IPv4 address.
func (c Client) Probe(ctx context.Context, ports []uint16) (Response, error) {
	var r Response
	if err := c.post(ctx, "/exposure", map[string][]uint16{"ports": ports}, &r); err != nil {
		return Response{}, err
	}
	if _, err := ipv4(r.IP); err != nil {
		return Response{}, err
	}
	if !validRegion(r.Region) {
		return Response{}, errors.New("pulse answered with an invalid region name")
	}
	// One result per requested port: a missing one would read as "no data" instead of an error.
	if len(r.Results) != len(ports) {
		return Response{}, errors.New("pulse did not answer for every requested port")
	}
	seen := map[uint16]bool{}
	for _, res := range r.Results {
		if !slices.Contains(ports, res.Port) || seen[res.Port] || !slices.Contains(States, res.State) {
			return Response{}, fmt.Errorf("pulse answered with an unexpected result for port %d", res.Port)
		}
		seen[res.Port] = true
	}
	return r, nil
}

func ipv4(s string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(s)
	if err != nil || !ip.Is4() {
		return netip.Addr{}, errors.New("pulse did not answer with an IPv4 address (exposure is IPv4 only)")
	}
	return ip, nil
}

func (c Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	u := *c.Base
	u.Path = path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var nerr net.Error
		if errors.As(err, &nerr) && nerr.Timeout() {
			return errors.New("pulse did not answer in time")
		}
		return fmt.Errorf("cannot reach pulse at %s", c.Base.Host)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return errors.New("cannot read pulse's answer")
	}
	if resp.StatusCode != http.StatusOK {
		e := &APIError{Status: resp.StatusCode}
		var body struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &body) == nil && body.Error != "" && body.Message != "" &&
			len(body.Error) <= 40 && strings.Trim(body.Error, "abcdefghijklmnopqrstuvwxyz0123456789_") == "" {
			e.Code, e.Message = body.Error, printable(body.Message, 200)
		}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			e.RetryAfter = time.Duration(min(s, 48*3600)) * time.Second // a huge value cannot overflow
		}
		return e
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil || dec.More() {
		return errors.New("pulse answered with JSON outside the contract")
	}
	return nil
}
