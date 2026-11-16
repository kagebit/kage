package actions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/model"
)

type fakeStopper struct {
	stopped []string
	err     error
}

func (f *fakeStopper) Stop(_ context.Context, id string) error {
	f.stopped = append(f.stopped, id)
	return f.err
}

func newExecutor(t *testing.T) (*Executor, *fakeStopper, *[]model.AllowEntry, *clock) {
	t.Helper()
	dir := t.TempDir()
	c := &clock{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	stopper := &fakeStopper{}
	var allowed []model.AllowEntry
	snooze, err := OpenSnooze(filepath.Join(dir, "snooze.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Executor{
		Docker: stopper,
		Allow:  func(a model.AllowEntry) error { allowed = append(allowed, a); return nil },
		Snooze: snooze,
		Log:    &Log{Path: filepath.Join(dir, "actions.log")},
		Now:    c.Now,
	}, stopper, &allowed, c
}

func TestStopStopsOnlyThatContainerAndIsLogged(t *testing.T) {
	ex, stopper, _, _ := newExecutor(t)
	if _, err := ex.Do(context.Background(), stop); err != nil {
		t.Fatal(err)
	}
	if len(stopper.stopped) != 1 || stopper.stopped[0] != "abc123" {
		t.Fatalf("stopped %v", stopper.stopped)
	}
	entries, err := ex.Log.Read()
	if err != nil || len(entries) != 1 || entries[0].Kind != "stop" || entries[0].Result != "ok" || entries[0].Service != "db" || entries[0].Actor != "telegram:0" {
		t.Fatalf("log: %+v %v", entries, err)
	}
	if mode := fileMode(t, ex.Log.Path); mode != 0o600 {
		t.Fatalf("log mode %o", mode)
	}
}

func TestFailedActionsAreLoggedToo(t *testing.T) {
	ex, stopper, _, _ := newExecutor(t)
	stopper.err = errors.New("no such container")
	if _, err := ex.Do(context.Background(), stop); err == nil {
		t.Fatal("expected the error")
	}
	entries, _ := ex.Log.Read()
	if len(entries) != 1 || !strings.Contains(entries[0].Result, "no such container") {
		t.Fatalf("log: %+v", entries)
	}
}

func TestAllowWritesAnEntryBoundToTheComposeFile(t *testing.T) {
	ex, _, allowed, _ := newExecutor(t)
	p := Pending{Kind: KindAllow, ContainerID: "abc", ComposeFile: "/srv/web/compose.yml", Service: "proxy", RuleID: "R4", Port: 8080}
	if _, err := ex.Do(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	want := model.AllowEntry{RuleID: "R4", Compose: "/srv/web/compose.yml", Service: "proxy", Port: 8080, Note: "allowed from Telegram on 2026-11-16"}
	if len(*allowed) != 1 || (*allowed)[0] != want {
		t.Fatalf("allowed %+v", *allowed)
	}
}

func TestAllowRefusesAPlainContainer(t *testing.T) {
	ex, _, allowed, _ := newExecutor(t)
	p := Pending{Kind: KindAllow, ContainerID: "abc", Service: "web", RuleID: "R4", Port: 80}
	if _, err := ex.Do(context.Background(), p); err == nil || len(*allowed) != 0 {
		t.Fatalf("a container without a compose file cannot be allowlisted: err=%v allowed=%v", err, *allowed)
	}
}

func TestSnoozeSilencesUntilTomorrow(t *testing.T) {
	ex, _, _, c := newExecutor(t)
	p := Pending{Kind: KindSnooze, ContainerID: "abc", ComposeFile: "/srv/a/compose.yml", Service: "db", RuleID: "R1", Port: 3306}
	if _, err := ex.Do(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	f := model.Finding{RuleID: "R1", Service: "db", ComposeFile: "/srv/a/compose.yml", Port: &model.Port{HostPort: 3306}}
	if !ex.Snooze.Active(f, "abc", c.Now()) {
		t.Fatal("snoozed finding should be silent")
	}
	if ex.Snooze.Active(f, "abc", c.Now().Add(24*time.Hour+time.Second)) {
		t.Fatal("the snooze should end after a day")
	}
	reopened, err := OpenSnooze(ex.Snooze.path)
	if err != nil || !reopened.Active(f, "abc", c.Now()) {
		t.Fatalf("snooze should survive a restart: %v", err)
	}
}

func TestUnknownKindNeverRuns(t *testing.T) {
	ex, stopper, allowed, _ := newExecutor(t)
	if _, err := ex.Do(context.Background(), Pending{Kind: "rm", ContainerID: "abc"}); err == nil {
		t.Fatal("an action outside the menu must fail")
	}
	if len(stopper.stopped) != 0 || len(*allowed) != 0 {
		t.Fatal("nothing should have run")
	}
}

func TestLogReadsAMissingFileAsEmpty(t *testing.T) {
	l := &Log{Path: filepath.Join(t.TempDir(), "none.log")}
	if e, err := l.Read(); err != nil || len(e) != 0 {
		t.Fatalf("%v %v", e, err)
	}
	if err := os.WriteFile(l.Path, []byte("{broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Read(); err == nil {
		t.Fatal("a corrupt log is an error, not silence")
	}
}
