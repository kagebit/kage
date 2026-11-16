// Package guard is the loop behind `kage guard run`: Docker start events become Telegram
// alerts with signed buttons, and pressed buttons become actions from the closed menu.
// It keeps no state of its own beyond what it has already sent in this run.
package guard

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kagebit/kage/internal/actions"
	"github.com/kagebit/kage/internal/model"
	"github.com/kagebit/kage/internal/notify/telegram"
	"github.com/kagebit/kage/internal/rules"
	"github.com/kagebit/kage/internal/scan"
)

type Docker interface {
	Starts(ctx context.Context) (<-chan string, <-chan error)
	Inspect(ctx context.Context, id string) (model.Service, error)
	ListServices(ctx context.Context) ([]model.Service, error)
}

type Bot interface {
	GetUpdates(ctx context.Context, offset int64, wait time.Duration) ([]telegram.Update, error)
	SendMessage(ctx context.Context, chat int64, text string, buttons [][]telegram.Button) (int64, error)
	EditMessage(ctx context.Context, chat, messageID int64, text string) error
	AnswerCallback(ctx context.Context, id, text string) error
}

type Guard struct {
	Docker Docker
	Bot    Bot
	Rules  *rules.Set
	Allow  func() []model.AllowEntry // read again for every alert, so "allow" takes effect at once
	Tokens *actions.Tokens
	Exec   *actions.Executor
	ChatID int64
	Host   string
	Lang   string
	Now    func() time.Time
	Logf   func(format string, args ...any) // never given message text from other chats
	Sleep  func(ctx context.Context, d time.Duration)
	Settle time.Duration // wait after a start event before inspecting, so ports are bound

	mu     sync.Mutex
	sent   map[string]bool // container|rule|port already alerted in this run
	window time.Time       // start of the current minute for the rate limit
	inWin  int
}

// MaxAlertsPerMinute caps a burst of starts; what is skipped is retried on the next
// start of that container or the next reconnection.
const MaxAlertsPerMinute = 20

// alerting is the set of rules that mean "a door is open to everyone".
var alerting = map[string]bool{"R1": true, "R4": true}

// Run blocks until ctx ends. The Docker stream and the Telegram poll reconnect on their own.
func (g *Guard) Run(ctx context.Context) error {
	if g.ChatID == 0 {
		return errors.New("no paired chat; run kage pair telegram first")
	}
	g.sent = map[string]bool{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); g.watch(ctx) }()
	go func() { defer wg.Done(); g.listen(ctx) }()
	wg.Wait()
	return nil
}

func backoff(attempt int) time.Duration {
	d := time.Second << min(attempt, 6) // 1 s up to about a minute
	return d
}

func (g *Guard) watch(ctx context.Context) {
	for attempt := 0; ctx.Err() == nil; attempt++ {
		ids, errs := g.Docker.Starts(ctx)
		// A full check on every (re)connection, so a start missed while disconnected is not lost.
		if list, err := g.Docker.ListServices(ctx); err == nil {
			attempt = 0
			for _, svc := range list {
				g.check(ctx, svc)
			}
		} else if ctx.Err() == nil {
			g.Logf("docker: %v", err)
		}
		for id := range ids {
			g.Sleep(ctx, g.Settle)
			svc, err := g.Docker.Inspect(ctx, id)
			if err != nil {
				if ctx.Err() == nil {
					g.Logf("docker inspect %s: %v", short(id), err)
				}
				continue
			}
			g.check(ctx, svc)
		}
		if err := <-errs; err != nil && ctx.Err() == nil {
			g.Logf("docker events: %v", err)
		}
		g.Sleep(ctx, backoff(attempt))
	}
}

// check sends one alert per open door of svc that is not allowed, snoozed or already sent.
func (g *Guard) check(ctx context.Context, svc model.Service) {
	allow := g.Allow()
	for _, f := range g.Rules.Evaluate([]model.Service{svc}) {
		if !alerting[f.RuleID] || f.Port == nil || f.Port.Exposure != model.ExposureAll {
			continue
		}
		if covered(allow, f) || g.Exec.Snooze.Active(f, svc.ContainerID, g.Now()) {
			continue
		}
		key := svc.ContainerID + "|" + f.RuleID + "|" + strconv.Itoa(int(f.Port.HostPort))
		g.mu.Lock()
		dup := g.sent[key]
		if now := g.Now(); now.Sub(g.window) >= time.Minute {
			g.window, g.inWin = now, 0
		}
		limited := !dup && g.inWin >= MaxAlertsPerMinute
		if !dup && !limited {
			g.sent[key] = true
			g.inWin++
		}
		g.mu.Unlock()
		if dup {
			continue
		}
		if limited {
			g.Logf("rate limit: alert for %s skipped", svc.Name)
			continue
		}
		if err := g.alert(ctx, svc, f); err != nil {
			g.mu.Lock()
			delete(g.sent, key) // try again on the next start or reconnection
			g.mu.Unlock()
			g.Logf("alert %s: %v", svc.Name, err)
		}
	}
}

// rearm forgets what was sent for a container, so its next start is checked afresh.
func (g *Guard) rearm(containerID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k := range g.sent {
		if strings.HasPrefix(k, containerID+"|") {
			delete(g.sent, k)
		}
	}
}

func covered(allow []model.AllowEntry, f model.Finding) bool {
	for _, a := range allow {
		if scan.Covers(a, f) {
			return true
		}
	}
	return false
}

func (g *Guard) alert(ctx context.Context, svc model.Service, f model.Finding) error {
	t := texts[g.lang()]
	base := actions.Pending{ContainerID: svc.ContainerID, ComposeFile: svc.ComposeFile, Service: svc.Name, RuleID: f.RuleID, Port: f.Port.HostPort}
	kinds := []actions.Kind{actions.KindStop, actions.KindAllow, actions.KindSnooze}
	if svc.ComposeFile == "" {
		kinds = []actions.Kind{actions.KindStop, actions.KindSnooze} // nothing stable to allowlist
	}
	var row []telegram.Button
	for _, k := range kinds {
		p := base
		p.Kind = k
		data, err := g.Tokens.Issue(g.ChatID, p)
		if err != nil {
			return err
		}
		row = append(row, telegram.Button{Text: t.button[k], Data: data})
	}
	_, err := g.Bot.SendMessage(ctx, g.ChatID, g.message(svc, f), [][]telegram.Button{row})
	return err
}

func (g *Guard) message(svc model.Service, f model.Finding) string {
	t := texts[g.lang()]
	lang := g.lang()
	where := svc.ComposeFile
	if where == "" {
		where = t.dockerRun
	}
	sev := strings.ToUpper(f.Severity)
	return fmt.Sprintf("🥷 Kage · %s · %s\n%s %s %s\n%s :%d · %s\n\n%s\n\n%s",
		g.Host, g.Now().Format("15:04"), sev, f.RuleID, g.Rules.Text(f.RuleID, "title", lang, f.Vars),
		svc.Name, f.Port.HostPort, where, g.Rules.Text(f.RuleID, "why", lang, f.Vars), t.expires)
}

func (g *Guard) lang() string {
	if g.Lang == "es" {
		return "es"
	}
	return "en"
}

func (g *Guard) listen(ctx context.Context) {
	var offset int64
	for attempt := 0; ctx.Err() == nil; {
		ups, err := g.Bot.GetUpdates(ctx, offset, 50*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			g.Logf("%v", err) // the client never puts the token in an error
			g.Sleep(ctx, backoff(attempt))
			attempt++
			continue
		}
		attempt = 0
		for _, u := range ups {
			offset = u.UpdateID + 1
			if u.CallbackQuery != nil {
				g.press(ctx, u.CallbackQuery)
			}
			// Text messages are ignored: there is no command to type, only buttons to press.
		}
	}
}

func (g *Guard) press(ctx context.Context, cb *telegram.CallbackQuery) {
	t := texts[g.lang()]
	if cb.Message == nil || cb.Message.Chat.ID != g.ChatID {
		g.Logf("ignored a button pressed outside the paired chat")
		return // no answer: nothing tells a stranger that this bot does anything
	}
	p, err := g.Tokens.Verify(g.ChatID, cb.Data)
	if err != nil {
		msg := t.bad
		switch {
		case errors.Is(err, actions.ErrExpired):
			msg = t.expired
		case errors.Is(err, actions.ErrUsed):
			msg = t.used
		}
		_ = g.Bot.AnswerCallback(ctx, cb.ID, msg)
		if !errors.Is(err, actions.ErrBadToken) {
			_ = g.Bot.EditMessage(ctx, g.ChatID, cb.Message.MessageID, msg)
		}
		return
	}
	result, err := g.Exec.Do(ctx, p)
	if err == nil && p.Kind == actions.KindStop {
		g.rearm(p.ContainerID) // if it comes back with the door open, say so again
	}
	line := fmt.Sprintf("🥷 Kage · %s :%d\n", p.Service, p.Port)
	if err != nil {
		line += "✖ " + t.failed + ": " + result
	} else {
		line += "✔ " + t.done[p.Kind]
	}
	_ = g.Bot.AnswerCallback(ctx, cb.ID, t.ok)
	if err := g.Bot.EditMessage(ctx, g.ChatID, cb.Message.MessageID, line); err != nil {
		g.Logf("%v", err)
	}
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

type strs struct {
	button                                             map[actions.Kind]string
	done                                               map[actions.Kind]string
	dockerRun, expires, bad, expired, used, failed, ok string
}

var texts = map[string]strs{
	"en": {
		button:    map[actions.Kind]string{actions.KindStop: "🛑 Stop", actions.KindAllow: "✅ It's intended", actions.KindSnooze: "⏰ Tomorrow"},
		done:      map[actions.Kind]string{actions.KindStop: "Stopped.", actions.KindAllow: "Added to the allowlist. kage will not warn about it again.", actions.KindSnooze: "Snoozed until tomorrow."},
		dockerRun: "started with docker run",
		expires:   "Buttons work for 10 minutes.",
		bad:       "Button not recognised.",
		expired:   "This button expired. Run kage scan for the current state.",
		used:      "This button was already used.",
		failed:    "Failed",
		ok:        "Done",
	},
	"es": {
		button:    map[actions.Kind]string{actions.KindStop: "🛑 Apagar", actions.KindAllow: "✅ Es intencionado", actions.KindSnooze: "⏰ Mañana"},
		done:      map[actions.Kind]string{actions.KindStop: "Apagado.", actions.KindAllow: "Añadido a la allowlist. kage no volverá a avisar de esto.", actions.KindSnooze: "Pospuesto hasta mañana."},
		dockerRun: "arrancado con docker run",
		expires:   "Los botones funcionan durante 10 minutos.",
		bad:       "Botón no reconocido.",
		expired:   "Este botón ha caducado. Ejecuta kage scan para ver el estado actual.",
		used:      "Este botón ya se usó.",
		failed:    "Falló",
		ok:        "Hecho",
	},
}
