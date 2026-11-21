package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// FixResult is what kagectl fix did to one compose file.
type FixResult struct {
	Changes []Change
	Backup  string
}

var ErrNothingToUndo = errors.New("nothing to undo")

// readCompose reads a compose file kage may write: a regular file, not a symlink
// (a symlink, or a path from a container label, could point at /etc; THREAT_MODEL T-T4).
func readCompose(path string) ([]byte, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is not a regular file (symlinks are refused)", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxComposeBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxComposeBytes {
		return nil, nil, fmt.Errorf("%s: larger than %d bytes", path, maxComposeBytes)
	}
	return data, info, nil
}

// PreviewFix returns the changes FixFile would make, without writing.
func PreviewFix(path string, ports map[string][]uint16) ([]Change, error) {
	data, _, err := readCompose(path)
	if err != nil {
		return nil, err
	}
	_, changes, err := BindLoopback(data, ports)
	return changes, err
}

// FixFile binds the given ports to 127.0.0.1, keeps a backup next to the file and logs
// what it did, so UndoLast can put it back.
func FixFile(path string, ports map[string][]uint16, actor string, log *Log, now func() time.Time) (FixResult, error) {
	data, info, err := readCompose(path)
	if err != nil {
		return FixResult{}, err
	}
	out, changes, err := BindLoopback(data, ports)
	if err != nil || len(changes) == 0 {
		return FixResult{Changes: changes}, err
	}
	id, err := newID() // before writing: a fix that cannot be logged is not made
	if err != nil {
		return FixResult{}, err
	}
	backup := fmt.Sprintf("%s.kage-%s.bak", path, now().UTC().Format("20060102T150405Z"))
	if err := writeNew(backup, data, info.Mode().Perm()); err != nil {
		return FixResult{}, fmt.Errorf("backup: %w", err)
	}
	if err := replace(path, out, info.Mode().Perm()); err != nil {
		return FixResult{}, err
	}
	sum := sha256.Sum256(out)
	if err := log.Append(Entry{ID: id, At: now(), Actor: actor, Kind: "fix", Compose: path, Backup: backup,
		Hash: hex.EncodeToString(sum[:]), Result: fmt.Sprintf("%d lines changed", len(changes))}); err != nil {
		return FixResult{Changes: changes, Backup: backup}, fmt.Errorf("fixed, but the action log could not be written: %w", err)
	}
	return FixResult{Changes: changes, Backup: backup}, nil
}

// UndoLast reverts the most recent action that can be undone and is not undone yet:
// a fix (the backup is restored only if the file is still exactly what the fix wrote,
// so an edit made since then is never overwritten) or a closed door (reopened).
func UndoLast(log *Log, actor string, now func() time.Time) (Entry, error) {
	return UndoLastWith(context.Background(), log, nil, actor, now)
}

// UndoLastWith is UndoLast with a firewall to reopen closed doors.
func UndoLastWith(ctx context.Context, log *Log, doors Doors, actor string, now func() time.Time) (Entry, error) {
	entries, err := log.Read()
	if err != nil {
		return Entry{}, err
	}
	undone := map[string]bool{}
	for _, e := range entries {
		if e.Kind == "undo" {
			undone[e.Undoes] = true
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.ID == "" || undone[e.ID] || e.Result != "ok" && e.Kind == "close" {
			continue
		}
		if e.Kind == "close" && e.Door != "" {
			if doors == nil {
				return e, errors.New("the last action closed a door; undo it with sudo, where the firewall can be changed")
			}
			if err := doors.OpenDoor(ctx, e.Door); err != nil {
				return e, err
			}
			id, _ := newID()
			if err := log.Append(Entry{ID: id, At: now(), Actor: actor, Kind: "undo", Undoes: e.ID, Service: e.Service, Port: e.Port, Result: "ok"}); err != nil {
				return e, fmt.Errorf("reopened, but the action log could not be written: %w", err)
			}
			return e, nil
		}
		if e.Kind != "fix" {
			continue
		}
		cur, info, err := readCompose(e.Compose)
		if err != nil {
			return e, err
		}
		sum := sha256.Sum256(cur)
		if hex.EncodeToString(sum[:]) != e.Hash {
			return e, fmt.Errorf("%s changed after the fix; restore %s by hand if you want it", e.Compose, e.Backup)
		}
		old, err := os.ReadFile(e.Backup)
		if err != nil {
			return e, fmt.Errorf("backup: %w", err)
		}
		if err := replace(e.Compose, old, info.Mode().Perm()); err != nil {
			return e, err
		}
		id, _ := newID()
		if err := log.Append(Entry{ID: id, At: now(), Actor: actor, Kind: "undo", Undoes: e.ID, Compose: e.Compose, Result: "ok"}); err != nil {
			return e, fmt.Errorf("restored, but the action log could not be written: %w", err)
		}
		return e, nil
	}
	return Entry{}, ErrNothingToUndo
}

func newID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// writeNew creates a file that must not exist yet, inside its directory opened as an
// os.Root, so nothing (a symlink, a swapped parent) can send it elsewhere.
func writeNew(path string, data []byte, mode os.FileMode) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := root.OpenFile(filepath.Base(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// replace writes a file atomically with the given mode, through an os.Root of its
// directory, so the temp file and the rename stay in that directory.
func replace(path string, data []byte, mode os.FileMode) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	suffix, err := newID()
	if err != nil {
		return err
	}
	tmpName := "." + filepath.Base(path) + "." + suffix
	tmp, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return root.Rename(tmpName, filepath.Base(path))
}
