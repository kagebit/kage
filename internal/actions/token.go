// Package actions is the only package that changes the system on the user's behalf:
// signed buttons, the closed menu of actions, and the action log.
package actions

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Kind is one entry of the closed menu. Nothing outside this list can ever run.
type Kind string

const (
	KindStop   Kind = "st" // docker stop
	KindAllow  Kind = "al" // add to the allowlist
	KindSnooze Kind = "sn" // remind tomorrow
	KindClose  Kind = "cd" // close the door in DOCKER-USER (v0.3)
	KindFix    Kind = "fx" // propose the compose fix: shows the diff and asks again
	KindFixOK  Kind = "fc" // the second confirmation: write the fix and recreate the service
)

func (k Kind) valid() bool {
	switch k {
	case KindStop, KindAllow, KindSnooze, KindClose, KindFix, KindFixOK:
		return true
	}
	return false
}

// TTL is how long a button works after it is sent.
const TTL = 10 * time.Minute

var (
	ErrStore    = errors.New("could not record the button press")
	ErrBadToken = errors.New("button not recognised")
	ErrExpired  = errors.New("button expired")
	ErrUsed     = errors.New("button already used")
)

// Pending is what a button does, kept on this machine. The button itself carries only
// a nonce and a MAC, so nothing in a forwarded message can change the action.
type Pending struct {
	Kind        Kind      `json:"kind"`
	Group       string    `json:"group,omitempty"` // the buttons of one alert: using one uses all
	ContainerID string    `json:"container_id"`
	ComposeFile string    `json:"compose_file,omitempty"`
	Project     string    `json:"project,omitempty"`
	WorkDir     string    `json:"work_dir,omitempty"`
	Files       []string  `json:"files,omitempty"`
	Service     string    `json:"service"`
	RuleID      string    `json:"rule"`
	Port        uint16    `json:"port,omitempty"`
	Proto       string    `json:"proto,omitempty"`
	ChatID      int64     `json:"chat_id"`
	Expires     time.Time `json:"expires"`
	Used        bool      `json:"used,omitempty"`
}

// Tokens signs and checks button data: v1.<kind>.<nonce>.<mac>, about 40 bytes, inside
// Telegram's 64-byte callback_data limit. The MAC covers kind, nonce, chat and expiry.
type Tokens struct {
	Key   []byte
	Now   func() time.Time
	Store *PendingStore
}

const minKeyLen = 32

func (t *Tokens) mac(kind Kind, nonce string, chat int64, expires time.Time) string {
	h := hmac.New(sha256.New, t.Key)
	fmt.Fprintf(h, "v1|%s|%s|%d|%d", kind, nonce, chat, expires.Unix())
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16])
}

// Issue stores the action and returns the callback data for its button.
func (t *Tokens) Issue(chat int64, p Pending) (string, error) {
	if len(t.Key) < minKeyLen {
		return "", errors.New("button key missing or too short; run kagectl pair telegram")
	}
	if !p.Kind.valid() {
		return "", fmt.Errorf("unknown action %q", p.Kind)
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw)
	p.ChatID, p.Used = chat, false
	p.Expires = t.Now().Add(TTL).Truncate(time.Second)
	if err := t.Store.put(nonce, p, t.Now()); err != nil {
		return "", err
	}
	return strings.Join([]string{"v1", string(p.Kind), nonce, t.mac(p.Kind, nonce, chat, p.Expires)}, "."), nil
}

// Verify checks a pressed button from chat and marks it used. A button pressed in another
// chat, or forged, fails without using up the real one.
func (t *Tokens) Verify(chat int64, data string) (Pending, error) {
	parts := strings.Split(data, ".")
	if len(parts) != 4 || parts[0] != "v1" || !Kind(parts[1]).valid() {
		return Pending{}, ErrBadToken
	}
	kind, nonce, mac := Kind(parts[1]), parts[2], parts[3]
	return t.Store.use(nonce, func(p Pending) error {
		want := t.mac(kind, nonce, chat, p.Expires)
		if p.Kind != kind || p.ChatID != chat || !hmac.Equal([]byte(want), []byte(mac)) {
			return ErrBadToken
		}
		if p.Used {
			return ErrUsed
		}
		if !t.Now().Before(p.Expires) {
			return ErrExpired
		}
		return nil
	})
}

// PendingStore keeps issued buttons on disk (0600) so they survive a restart of the guard.
type PendingStore struct {
	mu   sync.Mutex
	path string
	m    map[string]Pending
}

func OpenPending(path string) (*PendingStore, error) {
	s := &PendingStore{path: path, m: map[string]Pending{}}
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

func (s *PendingStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

func (s *PendingStore) put(nonce string, p Pending, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		if now.After(v.Expires) {
			delete(s.m, k) // expired and used buttons are kept only until they expire
		}
	}
	s.m[nonce] = p
	return s.save()
}

// use runs check on the stored action and marks it used if check passes.
func (s *PendingStore) use(nonce string, check func(Pending) error) (Pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[nonce]
	if !ok {
		return Pending{}, ErrBadToken
	}
	if err := check(p); err != nil {
		return Pending{}, err
	}
	before := map[string]Pending{}
	for k, v := range s.m {
		if k == nonce || (p.Group != "" && v.Group == p.Group) {
			before[k] = v
			v.Used = true
			s.m[k] = v
		}
	}
	if err := s.save(); err != nil {
		for k, v := range before { // nothing ran: leave every button as it was
			s.m[k] = v
		}
		return Pending{}, fmt.Errorf("%w: %v", ErrStore, err)
	}
	return p, nil
}

// NewGroup returns an ID shared by the buttons of one alert.
func NewGroup() (string, error) {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (s *PendingStore) save() error {
	data, err := json.Marshal(s.m)
	if err != nil {
		return err
	}
	return writePrivate(s.path, data)
}

// writePrivate replaces a file atomically, readable only by its owner.
func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
