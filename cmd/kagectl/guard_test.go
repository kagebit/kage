package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/actions"
	"github.com/kagebit/kage/internal/config"
	"github.com/kagebit/kage/internal/notify/telegram"
	"github.com/kagebit/kage/internal/scan"
	"github.com/kagebit/kage/internal/service"
)

// A made-up token of the right shape. These tests never reach the real Telegram API.
const testToken = "123456:TEST-not-a-real-token"

// fakeTelegram answers getMe, hands out one /start message with whatever code the
// terminal printed, and records what kage sends.
type fakeTelegram struct {
	mu   sync.Mutex
	code func() string
	sent []string
}

func (f *fakeTelegram) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if !strings.HasPrefix(r.URL.Path, "/bot"+testToken+"/") {
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"ok":false,"description":"Unauthorized"}`)
			return
		}
		switch method {
		case "getMe":
			_, _ = io.WriteString(w, `{"ok":true,"result":{"id":1,"username":"kage_test_bot"}}`)
		case "getUpdates":
			code := f.code()
			if code == "" {
				_, _ = io.WriteString(w, `{"ok":true,"result":[]}`)
				return
			}
			_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":5,"message":{"message_id":1,"chat":{"id":777},"from":{"id":777},"text":"/start `+code+`"}}]}`)
		case "sendMessage":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.sent = append(f.sent, body["text"].(string))
			f.mu.Unlock()
			_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":2}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func runGuard(t *testing.T, home string, env map[string]string, g guardDeps, args ...string) (string, error) {
	t.Helper()
	out := &syncBuffer{}
	if g.errOut == nil {
		g.errOut = out
	}
	if g.pairTimeout == 0 {
		g.pairTimeout = 3 * time.Second
	}
	d := deps{
		out: out, version: "test",
		getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return env[k]
		},
		readFile: os.ReadFile,
		docker:   func() (scan.Docker, func(), error) { return nil, nil, errors.New("no docker") },
		guard:    g,
	}
	cmd := newRoot(d)
	cmd.SetArgs(args)
	cmd.SetOut(out)
	cmd.SetErr(out)
	err := cmd.Execute()
	return out.String(), err
}

func TestPairTelegramStoresTheTokenOnlyInTheSecretsFile(t *testing.T) {
	home := t.TempDir()
	tg := &fakeTelegram{}
	srv := tg.server(t)
	g := guardDeps{
		readSecret: func(string) (string, error) { return testToken + "\n", nil },
		bot: func(tok string) *telegram.Client {
			return &telegram.Client{BaseURL: srv.URL, Token: tok, HTTP: srv.Client()}
		},
	}
	g.errOut = &syncBuffer{}
	// The fake chat answers with the code the terminal shows, as a person would.
	tg.code = func() string {
		_, after, ok := strings.Cut(printedOut.String(), "/start ")
		if !ok || len(after) < 6 {
			return ""
		}
		return after[:6]
	}
	out, err := runGuardWith(t, home, g, "pair", "telegram")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "@kage_test_bot") || !strings.Contains(out, "Paired") {
		t.Fatalf("output:\n%s", out)
	}
	if strings.Contains(out, testToken) {
		t.Fatal("the token was printed")
	}
	secPath := filepath.Join(home, ".config", "kage", "secrets")
	sec, err := config.LoadSecrets(secPath, func(string) string { return "" })
	if err != nil || sec.TelegramToken != testToken || len(sec.ButtonKey) != 64 {
		t.Fatalf("secrets %v", err)
	}
	cfg, err := config.Load(filepath.Join(home, ".config", "kage", "config.toml"))
	if err != nil || cfg.Telegram.ChatID != 777 {
		t.Fatalf("chat %d %v", cfg.Telegram.ChatID, err)
	}
	// the token is nowhere else under HOME
	_ = filepath.WalkDir(home, func(p string, e fs.DirEntry, _ error) error {
		if e.IsDir() || p == secPath {
			return nil
		}
		if data, _ := os.ReadFile(p); bytes.Contains(data, []byte(testToken)) {
			t.Errorf("token written to %s", p)
		}
		return nil
	})
	if len(tg.sent) != 1 || !strings.Contains(tg.sent[0], "paired") {
		t.Fatalf("confirmation message %v", tg.sent)
	}
}

// printedOut is what the pair command printed so far; the fake chat reads the code from it.
var printedOut = &syncBuffer{}

func runGuardWith(t *testing.T, home string, g guardDeps, args ...string) (string, error) {
	t.Helper()
	printedOut = &syncBuffer{}
	d := deps{
		out: printedOut, version: "test",
		getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		},
		readFile: os.ReadFile,
		docker:   func() (scan.Docker, func(), error) { return nil, nil, errors.New("no docker") },
		guard:    g,
	}
	if d.guard.pairTimeout == 0 {
		d.guard.pairTimeout = 3 * time.Second
	}
	cmd := newRoot(d)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return printedOut.String(), err
}

func TestPairRejectsABadTokenWithoutEchoingIt(t *testing.T) {
	tg := &fakeTelegram{code: func() string { return "" }}
	srv := tg.server(t)
	g := guardDeps{
		readSecret: func(string) (string, error) { return "999:WRONG-token-value", nil },
		bot: func(tok string) *telegram.Client {
			return &telegram.Client{BaseURL: srv.URL, Token: tok, HTTP: srv.Client()}
		},
	}
	out, err := runGuard(t, t.TempDir(), nil, g, "pair", "telegram")
	if err == nil || !strings.Contains(err.Error(), "Unauthorized") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(out+err.Error(), "WRONG-token") {
		t.Fatal("the bad token was echoed")
	}
}

func TestGuardOnOffStatus(t *testing.T) {
	var runs []string
	sd := service.Systemd{
		Euid: 0,
		Run: func(name string, args ...string) ([]byte, error) {
			runs = append(runs, name+" "+strings.Join(args, " "))
			return []byte("active"), nil
		},
		WriteFile: func(string, []byte) error { return nil },
		Owner:     func(string) (int, fs.FileMode, error) { return 0, 0o755, nil },
		Remove:    func(string) error { return nil },
		MkdirAll:  func(string) error { return nil },
	}
	g := guardDeps{
		systemd:    sd,
		lookupHome: func(u string) (string, error) { return "/home/" + u, nil },
		executable: func() (string, error) { return "/usr/local/bin/kagectl", nil },
	}
	out, err := runGuard(t, "/root", map[string]string{"SUDO_USER": "alice"}, g, "guard", "on")
	if err != nil || !strings.Contains(out, "runs as alice") {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := runGuard(t, "/root", nil, g, "guard", "off"); err != nil || !strings.Contains(out, "is off") {
		t.Fatalf("%v\n%s", err, out)
	}
	home := t.TempDir()
	out, err = runGuard(t, home, nil, g, "guard", "status")
	if err != nil || !strings.Contains(out, "service    active") || !strings.Contains(out, "not paired") || !strings.Contains(out, "0 logged") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestGuardRunNeedsPairing(t *testing.T) {
	g := guardDeps{docker: func() (guardDocker, func(), error) { return nil, func() {}, nil }}
	if _, err := runGuard(t, t.TempDir(), nil, g, "guard", "run"); err == nil || !strings.Contains(err.Error(), "pair") {
		t.Fatalf("got %v", err)
	}
}

func TestLogPrintsActions(t *testing.T) {
	home := t.TempDir()
	l := &actions.Log{Path: filepath.Join(home, ".local", "state", "kage", "actions.log")}
	if err := l.Append(actions.Entry{At: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC), Kind: "stop", Service: "db", RuleID: "R1", Port: 3306, Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	out, err := runGuard(t, home, nil, guardDeps{}, "log")
	if err != nil || !strings.Contains(out, "stop") || !strings.Contains(out, "db:3306") || !strings.Contains(out, "ok") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, _ = runGuard(t, t.TempDir(), nil, guardDeps{}, "log")
	if !strings.Contains(out, "No actions yet") {
		t.Fatal(out)
	}
}

// sudo kagectl guard status must report the pairing of the user who ran sudo (the one the
// service runs as), not root's, and must not read that user's token as root.
func TestGuardStatusUnderSudoReadsTheSudoUser(t *testing.T) {
	userHome := t.TempDir()
	dir := filepath.Join(userHome, ".config", "kage")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[telegram]\nchat_id = 42\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secrets"), []byte("telegram_token = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := guardDeps{
		systemd:    service.Systemd{Euid: 0, Run: func(string, ...string) ([]byte, error) { return []byte("active"), nil }},
		lookupHome: func(u string) (string, error) { return userHome, nil },
	}
	out, err := runGuard(t, t.TempDir(), map[string]string{"SUDO_USER": "alice"}, g, "guard", "status")
	if err != nil || !strings.Contains(out, "telegram   paired") {
		t.Fatalf("%v\n%s", err, out)
	}
}
