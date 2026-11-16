package actions

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/kagebit/kage/internal/model"
)

// Stopper is the one Docker call the v0.2 menu needs.
type Stopper interface {
	Stop(ctx context.Context, containerID string) error
}

// Executor runs an action from the closed menu and logs it, whatever the outcome.
type Executor struct {
	Docker Stopper
	Allow  func(model.AllowEntry) error // appends to config.toml
	Snooze *SnoozeStore
	Log    *Log
	Now    func() time.Time
}

// SnoozeFor is how long "Tomorrow" silences a finding.
const SnoozeFor = 24 * time.Hour

// Do returns a short result for the message the button lives in.
func (e *Executor) Do(ctx context.Context, p Pending) (string, error) {
	var err error
	switch p.Kind {
	case KindStop:
		err = e.Docker.Stop(ctx, p.ContainerID)
	case KindAllow:
		if p.ComposeFile == "" {
			err = errors.New("this container was not started from a compose file, so there is nothing stable to allowlist")
			break
		}
		err = e.Allow(model.AllowEntry{RuleID: p.RuleID, Compose: p.ComposeFile, Service: p.Service, Port: p.Port,
			Note: "allowed from Telegram on " + e.Now().Format("2006-01-02")})
	case KindSnooze:
		err = e.Snooze.Add(SnoozeKey(p.ComposeFile, p.ContainerID, p.Service, p.RuleID, p.Port), e.Now().Add(SnoozeFor))
	default:
		return "", fmt.Errorf("unknown action %q", p.Kind)
	}
	result := "ok"
	if err != nil {
		result = err.Error()
	}
	if logErr := e.Log.Append(Entry{At: e.Now(), Actor: "telegram:" + strconv.FormatInt(p.ChatID, 10), Kind: p.Kind.Name(), Service: p.Service, Container: short(p.ContainerID),
		Compose: p.ComposeFile, RuleID: p.RuleID, Port: p.Port, Result: result}); logErr != nil && err == nil {
		err = fmt.Errorf("done, but the action log could not be written: %w", logErr)
	}
	return result, err
}

// Name is the word used in the log and in `kage log`.
func (k Kind) Name() string {
	return map[Kind]string{KindStop: "stop", KindAllow: "allow", KindSnooze: "snooze"}[k]
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// Entry is one line of ~/.local/state/kage/actions.log (JSON lines).
type Entry struct {
	At        time.Time `json:"at"`
	Actor     string    `json:"actor"` // telegram:<chat_id>
	Kind      string    `json:"kind"`
	Service   string    `json:"service"`
	Container string    `json:"container"`
	Compose   string    `json:"compose,omitempty"`
	RuleID    string    `json:"rule"`
	Port      uint16    `json:"port,omitempty"`
	Result    string    `json:"result"`
	ID        string    `json:"id,omitempty"`
	Backup    string    `json:"backup,omitempty"` // fix: the copy undo restores
	Hash      string    `json:"hash,omitempty"`   // fix: sha256 of what the fix wrote
	Undoes    string    `json:"undoes,omitempty"` // undo: the ID it reverted
}

// Log appends to a file only its owner can read.
type Log struct {
	mu   sync.Mutex
	Path string
}

func (l *Log) Append(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(l.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	line, err := json.Marshal(e)
	if err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (l *Log) Read() ([]Entry, error) {
	f, err := os.Open(l.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Entry
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return out, fmt.Errorf("%s line %d: %w", l.Path, n, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// SnoozeKey names a finding the same way across restarts of its container: by compose
// file and service when there is one, by container ID otherwise.
func SnoozeKey(compose, containerID, service, rule string, port uint16) string {
	who := "id:" + containerID
	if compose != "" {
		who = "compose:" + filepath.Clean(compose) + "|" + service
	}
	return who + "|" + rule + "|" + strconv.Itoa(int(port))
}

// SnoozeStore keeps "remind me tomorrow" on disk (0600).
type SnoozeStore struct {
	mu   sync.Mutex
	path string
	m    map[string]time.Time
}

func OpenSnooze(path string) (*SnoozeStore, error) {
	s := &SnoozeStore{path: path, m: map[string]time.Time{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s *SnoozeStore) Add(key string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := until.Add(-SnoozeFor)
	for k, v := range s.m {
		if v.Before(now) {
			delete(s.m, k) // expired
		}
	}
	s.m[key] = until
	data, err := json.Marshal(s.m)
	if err != nil {
		return err
	}
	return writePrivate(s.path, data)
}

// Active reports whether a finding of this container is snoozed at now.
func (s *SnoozeStore) Active(f model.Finding, containerID string, now time.Time) bool {
	var port uint16
	if f.Port != nil {
		port = f.Port.HostPort
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.m[SnoozeKey(f.ComposeFile, containerID, f.Service, f.RuleID, port)]
	return ok && now.Before(until)
}
