package actions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixRig(t *testing.T) (string, *Log, *clock) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(path, []byte(composeIn), 0o640); err != nil {
		t.Fatal(err)
	}
	return path, &Log{Path: filepath.Join(dir, "state", "actions.log")}, &clock{t: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC)}
}

func TestFixWritesTheFileKeepsABackupAndLogs(t *testing.T) {
	path, log, c := fixRig(t)
	res, err := FixFile(path, map[string][]uint16{"db": {3306}}, "cli", log, c.Now)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), `"127.0.0.1:3306:3306"`) || len(res.Changes) != 1 {
		t.Fatalf("file not patched:\n%s", got)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed to %o", fi.Mode().Perm())
	}
	backup, err := os.ReadFile(res.Backup)
	if err != nil || string(backup) != composeIn {
		t.Fatalf("backup %q: %v", res.Backup, err)
	}
	entries, _ := log.Read()
	if len(entries) != 1 || entries[0].Kind != "fix" || entries[0].Backup != res.Backup || entries[0].Hash == "" || entries[0].ID == "" {
		t.Fatalf("log %+v", entries)
	}
}

func TestUndoRestoresTheBackupOnce(t *testing.T) {
	path, log, c := fixRig(t)
	if _, err := FixFile(path, map[string][]uint16{"db": {3306}}, "cli", log, c.Now); err != nil {
		t.Fatal(err)
	}
	e, err := UndoLast(log, "cli", c.Now)
	if err != nil || e.Kind != "fix" {
		t.Fatalf("%+v %v", e, err)
	}
	if got, _ := os.ReadFile(path); string(got) != composeIn {
		t.Fatalf("not restored:\n%s", got)
	}
	if _, err := UndoLast(log, "cli", c.Now); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("second undo: %v", err)
	}
}

func TestUndoRefusesWhenTheFileChangedSinceTheFix(t *testing.T) {
	path, log, c := fixRig(t)
	if _, err := FixFile(path, map[string][]uint16{"db": {3306}}, "cli", log, c.Now); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("services: {}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := UndoLast(log, "cli", c.Now); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "services: {}\n" {
		t.Fatal("undo overwrote the user's edit")
	}
}

func TestFixRefusesSymlinksAndDoesNothingWithoutChanges(t *testing.T) {
	path, log, c := fixRig(t)
	link := filepath.Join(filepath.Dir(path), "link.yml")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := FixFile(link, map[string][]uint16{"db": {3306}}, "cli", log, c.Now); err == nil {
		t.Fatal("a symlink could point anywhere; fix must refuse it")
	}
	res, err := FixFile(path, map[string][]uint16{"db": {9}}, "cli", log, c.Now)
	if err != nil || len(res.Changes) != 0 || res.Backup != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if entries, _ := log.Read(); len(entries) != 0 {
		t.Fatal("nothing changed, nothing logged")
	}
}

func TestPreviewDoesNotWrite(t *testing.T) {
	path, _, _ := fixRig(t)
	changes, err := PreviewFix(path, map[string][]uint16{"db": {3306}})
	if err != nil || len(changes) != 1 {
		t.Fatalf("%v %v", changes, err)
	}
	if got, _ := os.ReadFile(path); string(got) != composeIn {
		t.Fatal("preview wrote the file")
	}
}
