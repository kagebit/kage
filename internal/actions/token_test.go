package actions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

func newTokens(t *testing.T) (*Tokens, *clock) {
	t.Helper()
	c := &clock{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	store, err := OpenPending(filepath.Join(t.TempDir(), "pending.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Tokens{Key: []byte("0123456789abcdef0123456789abcdef"), Now: c.Now, Store: store}, c
}

var stop = Pending{Kind: KindStop, ContainerID: "abc123", Service: "db", RuleID: "R1", Port: 3306}

func TestTokenRoundTripAndFitsTelegram(t *testing.T) {
	tk, _ := newTokens(t)
	data, err := tk.Issue(42, stop)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 64 || !strings.HasPrefix(data, "v1.") {
		t.Fatalf("callback_data must start with v1. and fit 64 bytes: %q (%d)", data, len(data))
	}
	got, err := tk.Verify(42, data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != KindStop || got.ContainerID != "abc123" || got.Port != 3306 {
		t.Fatalf("pending action changed: %+v", got)
	}
}

func TestTokenIsSingleUse(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	if _, err := tk.Verify(42, data); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Verify(42, data); !errors.Is(err, ErrUsed) {
		t.Fatalf("replayed button: got %v, want ErrUsed", err)
	}
}

func TestTokenExpiresAfterTenMinutes(t *testing.T) {
	tk, c := newTokens(t)
	data, _ := tk.Issue(42, stop)
	c.t = c.t.Add(10*time.Minute + time.Second)
	if _, err := tk.Verify(42, data); !errors.Is(err, ErrExpired) {
		t.Fatalf("got %v, want ErrExpired", err)
	}
}

func TestTokenIsBoundToThePairedChat(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	// A forwarded button pressed in another chat must not run, and must not burn the nonce.
	if _, err := tk.Verify(7, data); !errors.Is(err, ErrBadToken) {
		t.Fatalf("other chat: got %v, want ErrBadToken", err)
	}
	if _, err := tk.Verify(42, data); err != nil {
		t.Fatalf("the real chat should still work: %v", err)
	}
}

func TestTamperedTokensAreRejected(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	parts := strings.Split(data, ".")
	for name, bad := range map[string]string{
		"other kind":   strings.Join([]string{parts[0], string(KindAllow), parts[2], parts[3]}, "."),
		"flipped mac":  strings.Join([]string{parts[0], parts[1], parts[2], flip(parts[3])}, "."),
		"other nonce":  strings.Join([]string{parts[0], parts[1], flip(parts[2]), parts[3]}, "."),
		"old version":  "v0" + data[2:],
		"garbage":      "hello",
		"empty":        "",
		"extra fields": data + ".x",
	} {
		if _, err := tk.Verify(42, bad); !errors.Is(err, ErrBadToken) {
			t.Errorf("%s: got %v, want ErrBadToken", name, err)
		}
	}
}

func TestAnotherKeyCannotForgeTokens(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	other := &Tokens{Key: []byte("ffffffffffffffffffffffffffffffff"), Now: tk.Now, Store: tk.Store}
	if _, err := other.Verify(42, data); !errors.Is(err, ErrBadToken) {
		t.Fatalf("got %v, want ErrBadToken", err)
	}
}

func TestPendingSurvivesARestartAndIsPrivate(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	reopened, err := OpenPending(tk.Store.path)
	if err != nil {
		t.Fatal(err)
	}
	tk.Store = reopened
	if _, err := tk.Verify(42, data); err != nil {
		t.Fatalf("a button issued before a restart should still work: %v", err)
	}
	if mode := fileMode(t, reopened.path); mode != 0o600 {
		t.Fatalf("pending actions file mode %o, want 600", mode)
	}
}

func TestExpiredPendingIsPrunedOnIssue(t *testing.T) {
	tk, c := newTokens(t)
	_, _ = tk.Issue(42, stop)
	c.t = c.t.Add(time.Hour)
	_, _ = tk.Issue(42, stop)
	if n := tk.Store.Len(); n != 1 {
		t.Fatalf("expired actions should be dropped, store has %d", n)
	}
}

func TestIssueNeedsAKey(t *testing.T) {
	tk, _ := newTokens(t)
	tk.Key = []byte("short")
	if _, err := tk.Issue(42, stop); err == nil {
		t.Fatal("a short HMAC key must be refused")
	}
}

func flip(s string) string {
	b := []byte(s)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	return string(b)
}

func TestButtonsOfAGroupAreUsedTogether(t *testing.T) {
	tk, _ := newTokens(t)
	a, b := stop, stop
	a.Group, b.Group = "g1", "g1"
	b.Kind = KindSnooze
	da, _ := tk.Issue(42, a)
	db, _ := tk.Issue(42, b)
	if _, err := tk.Verify(42, da); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Verify(42, db); !errors.Is(err, ErrUsed) {
		t.Fatalf("sibling: got %v, want ErrUsed", err)
	}
}

func TestAPressThatCannotBeSavedLeavesTheButtonUsable(t *testing.T) {
	tk, _ := newTokens(t)
	data, _ := tk.Issue(42, stop)
	dir := filepath.Dir(tk.Store.path)
	if err := os.Chmod(dir, 0o500); err != nil { // read-only: save fails
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if _, err := tk.Verify(42, data); !errors.Is(err, ErrStore) {
		t.Fatalf("got %v, want ErrStore", err)
	}
	_ = os.Chmod(dir, 0o700)
	if _, err := tk.Verify(42, data); err != nil {
		t.Fatalf("the button should still work after a failed save: %v", err)
	}
}
