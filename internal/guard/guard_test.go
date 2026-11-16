package guard

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/actions"
	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/notify/telegram"
	"github.com/kagebit/kage/internal/rules"
)

const chat = 4242

// fakeDocker hands out one stream per Starts call; the test pushes container IDs into it.
type fakeDocker struct {
	mu       sync.Mutex
	services map[string]model.Service
	running  []model.Service
	starts   chan string
	stopped  []string
}

func (d *fakeDocker) Starts(ctx context.Context) (<-chan string, <-chan error) {
	errs := make(chan error, 1)
	out := make(chan string)
	go func() {
		defer close(out)
		defer close(errs)
		for {
			select {
			case <-ctx.Done():
				return
			case id := <-d.starts:
				select {
				case out <- id:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, errs
}

func (d *fakeDocker) Inspect(_ context.Context, id string) (model.Service, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, ok := d.services[id]
	if !ok {
		return model.Service{}, errors.New("no such container")
	}
	return s, nil
}

func (d *fakeDocker) ListServices(context.Context) ([]model.Service, error) { return d.running, nil }

func (d *fakeDocker) Stop(_ context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stopped = append(d.stopped, id)
	return nil
}

type sent struct {
	chat    int64
	text    string
	buttons [][]telegram.Button
}

// fakeBot records what the guard sends and feeds it updates the test pushes.
type fakeBot struct {
	mu      sync.Mutex
	sent    []sent
	edits   []string
	answers []string
	updates chan []telegram.Update
}

func (b *fakeBot) GetUpdates(ctx context.Context, _ int64, _ time.Duration) ([]telegram.Update, error) {
	select {
	case u := <-b.updates:
		return u, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *fakeBot) SendMessage(_ context.Context, chat int64, text string, buttons [][]telegram.Button) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent = append(b.sent, sent{chat, text, buttons})
	return int64(len(b.sent)), nil
}

func (b *fakeBot) EditMessage(_ context.Context, _, _ int64, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.edits = append(b.edits, text)
	return nil
}

func (b *fakeBot) AnswerCallback(_ context.Context, _, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.answers = append(b.answers, text)
	return nil
}

func (b *fakeBot) snapshot() ([]sent, []string, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]sent(nil), b.sent...), append([]string(nil), b.edits...), append([]string(nil), b.answers...)
}

type rig struct {
	g      *Guard
	docker *fakeDocker
	bot    *fakeBot
	allow  *[]model.AllowEntry
	cancel context.CancelFunc
	done   chan struct{}
}

var exposedDB = model.Service{
	Name: "db", Source: model.SourceRuntime, ContainerID: "c-db-0123456789", Image: "mariadb:11.4",
	ComposeFile: "/srv/homelab/compose.yml", MemoryLimit: 1 << 30, HasHealthcheck: true, RestartPolicy: "always",
	Ports: []model.Port{{HostPort: 3306, ContainerPort: 3306, Proto: "tcp", Exposure: model.ExposureAll}},
}

func start(t *testing.T, running ...model.Service) *rig {
	t.Helper()
	return startWith(t, nil, running...)
}

func startWith(t *testing.T, mod func(*Guard), running ...model.Service) *rig {
	t.Helper()
	set, err := rules.Default()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pending, _ := actions.OpenPending(filepath.Join(dir, "pending.json"))
	snooze, _ := actions.OpenSnooze(filepath.Join(dir, "snooze.json"))
	now := func() time.Time { return time.Date(2026, 11, 16, 9, 30, 0, 0, time.UTC) }
	docker := &fakeDocker{services: map[string]model.Service{exposedDB.ContainerID: exposedDB}, running: running, starts: make(chan string)}
	bot := &fakeBot{updates: make(chan []telegram.Update)}
	var allow []model.AllowEntry
	g := &Guard{
		Docker: docker, Bot: bot, Rules: set, ChatID: chat, Host: "homelab", Lang: "en", Now: now,
		Allow:  func() []model.AllowEntry { return allow },
		Tokens: &actions.Tokens{Key: []byte(strings.Repeat("k", 32)), Now: now, Store: pending},
		Exec: &actions.Executor{Docker: docker, Snooze: snooze, Now: now, Log: &actions.Log{Path: filepath.Join(dir, "actions.log")},
			Allow: func(a model.AllowEntry) error { allow = append(allow, a); return nil }},
		Logf:  func(string, ...any) {},
		Sleep: func(context.Context, time.Duration) {},
	}
	if mod != nil {
		mod(g)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = g.Run(ctx); close(done) }()
	r := &rig{g, docker, bot, &allow, cancel, done}
	t.Cleanup(r.stop)
	return r
}

func (r *rig) stop() {
	r.cancel()
	<-r.done
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (r *rig) press(data string, fromChat int64) {
	r.bot.updates <- []telegram.Update{{UpdateID: 1, CallbackQuery: &telegram.CallbackQuery{
		ID: "cb", Data: data, Message: &telegram.Message{MessageID: 1, Chat: telegram.Chat{ID: fromChat}}}}}
}

func TestAStartWithAnOpenDoorSendsOneAlertWithButtons(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	msg := s[0]
	if msg.chat != chat || !strings.Contains(msg.text, "db :3306") || !strings.Contains(msg.text, "R1") || !strings.Contains(msg.text, "homelab") {
		t.Fatalf("alert text:\n%s", msg.text)
	}
	if len(msg.buttons) != 1 || len(msg.buttons[0]) != 3 {
		t.Fatalf("want stop, allow and snooze: %+v", msg.buttons)
	}
	for _, b := range msg.buttons[0] {
		if len(b.Data) > 64 || !strings.HasPrefix(b.Data, "v1.") {
			t.Fatalf("button data %q", b.Data)
		}
	}
	// the same container starting again in this run is not alerted twice
	r.docker.starts <- exposedDB.ContainerID
	time.Sleep(50 * time.Millisecond)
	if s, _, _ := r.bot.snapshot(); len(s) != 1 {
		t.Fatalf("duplicate alert: %d", len(s))
	}
}

func TestRunningContainersAreCheckedOnConnect(t *testing.T) {
	r := start(t, exposedDB)
	waitFor(t, "an alert for a container already running", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
}

func TestPressingStopStopsTheContainerAndEditsTheMessage(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	r.press(s[0].buttons[0][0].Data, chat)
	waitFor(t, "the edit", func() bool { _, e, _ := r.bot.snapshot(); return len(e) == 1 })
	_, edits, answers := r.bot.snapshot()
	if !strings.Contains(edits[0], "Stopped") || answers[0] != "Working on it" {
		t.Fatalf("edit %q answers %v", edits[0], answers)
	}
	r.docker.mu.Lock()
	if len(r.docker.stopped) != 1 || r.docker.stopped[0] != exposedDB.ContainerID {
		t.Fatalf("stopped %v", r.docker.stopped)
	}
	r.docker.mu.Unlock()
	// started again after a stop: the door is open again, so it is alerted again
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "a new alert after the restart", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 2 })
}

func TestAReplayedButtonDoesNothing(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	data := s[0].buttons[0][0].Data
	r.press(data, chat)
	waitFor(t, "first press", func() bool { _, _, a := r.bot.snapshot(); return len(a) == 1 })
	r.press(data, chat)
	waitFor(t, "second press", func() bool { _, _, a := r.bot.snapshot(); return len(a) == 2 })
	_, edits, answers := r.bot.snapshot()
	if !strings.Contains(answers[1], "already used") {
		t.Fatalf("answers %v", answers)
	}
	if len(edits) != 1 || !strings.Contains(edits[0], "Stopped") {
		t.Fatalf("a second press must not overwrite the result: %v", edits)
	}
	r.docker.mu.Lock()
	defer r.docker.mu.Unlock()
	if len(r.docker.stopped) != 1 {
		t.Fatalf("the replay ran again: %v", r.docker.stopped)
	}
}

func TestAButtonFromAnotherChatIsRefused(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	r.press(s[0].buttons[0][0].Data, 999) // the message was forwarded to someone else
	// then the real chat presses it: proof the first press was processed and burned nothing
	r.press(s[0].buttons[0][2].Data, chat)
	waitFor(t, "the real press", func() bool { _, _, a := r.bot.snapshot(); return len(a) == 1 })
	if _, edits, _ := r.bot.snapshot(); len(edits) != 1 || !strings.Contains(edits[0], "Snoozed") {
		t.Fatalf("the stranger got an answer or the real press failed: %v", edits)
	}
	r.docker.mu.Lock()
	defer r.docker.mu.Unlock()
	if len(r.docker.stopped) != 0 {
		t.Fatal("a forwarded button stopped a container")
	}
}

func TestAllowAddsAnEntryAndSilencesTheNextStart(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	r.press(s[0].buttons[0][1].Data, chat)
	waitFor(t, "the allow", func() bool { _, e, _ := r.bot.snapshot(); return len(e) == 1 })
	want := model.AllowEntry{RuleID: "R1", Compose: "/srv/homelab/compose.yml", Service: "db", Port: 3306, Note: "allowed from Telegram on 2026-11-16"}
	if len(*r.allow) != 1 || (*r.allow)[0] != want {
		t.Fatalf("allow %+v", *r.allow)
	}
	r.g.mu.Lock()
	r.g.sent = map[string]bool{} // a new run of the container
	r.g.mu.Unlock()
	r.docker.starts <- exposedDB.ContainerID
	time.Sleep(50 * time.Millisecond)
	if s, _, _ := r.bot.snapshot(); len(s) != 1 {
		t.Fatal("an allowed finding was alerted again")
	}
}

func TestAPlainContainerGetsNoAllowButton(t *testing.T) {
	plain := exposedDB
	plain.ComposeFile = ""
	plain.ContainerID = "c-plain"
	r := start(t, plain)
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	if len(s[0].buttons[0]) != 2 || !strings.Contains(s[0].text, "docker run") {
		t.Fatalf("buttons %+v text %q", s[0].buttons, s[0].text)
	}
}

func TestLoopbackPortsAndOtherRulesDoNotAlert(t *testing.T) {
	quiet := exposedDB
	quiet.ContainerID = "c-quiet"
	quiet.Ports = []model.Port{{HostIP: "127.0.0.1", HostPort: 3306, ContainerPort: 3306, Proto: "tcp", Exposure: model.ExposureLoopback}}
	quiet.Privileged = true // R3 is reported by scan, not pushed to the phone
	r := start(t, quiet)
	time.Sleep(50 * time.Millisecond)
	if s, _, _ := r.bot.snapshot(); len(s) != 0 {
		t.Fatalf("unexpected alert: %+v", s)
	}
}

func TestRunNeedsAPairedChat(t *testing.T) {
	g := &Guard{}
	if err := g.Run(context.Background()); err == nil {
		t.Fatal("expected an error without a chat")
	}
}

func TestSpanishAlert(t *testing.T) {
	r := startWith(t, func(g *Guard) { g.Lang = "es" })
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	if s[0].buttons[0][0].Text != "🛑 Apagar" || !strings.Contains(s[0].text, "10 minutos") {
		t.Fatalf("%+v", s[0])
	}
}

func TestABurstOfStartsIsRateLimited(t *testing.T) {
	var many []model.Service
	for i := 0; i < MaxAlertsPerMinute+5; i++ {
		s := exposedDB
		s.ContainerID = fmt.Sprintf("c-%02d", i)
		many = append(many, s)
	}
	r := start(t, many...)
	waitFor(t, "the alerts", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == MaxAlertsPerMinute })
	time.Sleep(50 * time.Millisecond)
	if s, _, _ := r.bot.snapshot(); len(s) != MaxAlertsPerMinute {
		t.Fatalf("sent %d alerts in one minute", len(s))
	}
}

func TestTheButtonsOfOneAlertAreUsedTogether(t *testing.T) {
	r := start(t)
	r.docker.starts <- exposedDB.ContainerID
	waitFor(t, "an alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
	s, _, _ := r.bot.snapshot()
	r.press(s[0].buttons[0][2].Data, chat) // Tomorrow
	waitFor(t, "first press", func() bool { _, _, a := r.bot.snapshot(); return len(a) == 1 })
	r.press(s[0].buttons[0][0].Data, chat) // then Stop on the same alert, before the edit landed
	waitFor(t, "second press", func() bool { _, _, a := r.bot.snapshot(); return len(a) == 2 })
	_, _, answers := r.bot.snapshot()
	if !strings.Contains(answers[1], "already used") {
		t.Fatalf("a sibling button still worked: %v", answers)
	}
	r.docker.mu.Lock()
	defer r.docker.mu.Unlock()
	if len(r.docker.stopped) != 0 {
		t.Fatal("stop ran after snooze on the same alert")
	}
}

// failingBot fails the first sends, like Telegram being down for a while.
type failingBot struct {
	*fakeBot
	mu    sync.Mutex
	fails int
}

func (b *failingBot) SendMessage(ctx context.Context, chat int64, text string, buttons [][]telegram.Button) (int64, error) {
	b.mu.Lock()
	if b.fails > 0 {
		b.fails--
		b.mu.Unlock()
		return 0, errors.New("telegram sendMessage: connection refused")
	}
	b.mu.Unlock()
	return b.fakeBot.SendMessage(ctx, chat, text, buttons)
}

func TestAFailedAlertIsRetriedByThePeriodicCheck(t *testing.T) {
	var bot *failingBot
	r := startWith(t, func(g *Guard) {
		bot = &failingBot{fakeBot: g.Bot.(*fakeBot), fails: 1}
		g.Bot = bot
		g.Recheck = 20 * time.Millisecond
	}, exposedDB)
	waitFor(t, "the retried alert", func() bool { s, _, _ := r.bot.snapshot(); return len(s) == 1 })
}
