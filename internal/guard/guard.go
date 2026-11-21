// Package guard is the loop behind `kagectl guard run`: Docker start events become Telegram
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
	// ReadFile reads a compose file named by container labels (scan.ReadRegular).
	ReadFile func(string) ([]byte, error)
	// Recheck is how often every running container is checked again, so an alert that
	// failed (Telegram down) or was rate limited is retried. Zero means 5 minutes.
	Recheck time.Duration

	mu     sync.Mutex
	sent   map[string]bool // container|rule|port already alerted in this run
	window time.Time       // start of the current minute for the rate limit
	inWin  int
}

// MaxAlertsPerMinute caps a burst of starts; what is skipped is retried by the periodic
// check (Recheck).
const MaxAlertsPerMinute = 20

// alerting is the set of rules that mean "a door is open to everyone".
var alerting = map[string]bool{"R1": true, "R4": true}

// Run blocks until ctx ends. The Docker stream and the Telegram poll reconnect on their own.
func (g *Guard) Run(ctx context.Context) error {
	if g.ChatID == 0 {
		return errors.New("no paired chat; run kagectl pair telegram first")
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
		if g.checkAll(ctx) {
			attempt = 0
		}
		every := g.Recheck
		if every <= 0 {
			every = 5 * time.Minute
		}
		tick := time.NewTicker(every)
	stream:
		for {
			select {
			case <-tick.C:
				g.checkAll(ctx)
			case id, ok := <-ids:
				if !ok {
					break stream
				}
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
		}
		tick.Stop()
		if err := <-errs; err != nil && ctx.Err() == nil {
			g.Logf("docker events: %v", err)
		}
		g.Sleep(ctx, backoff(attempt))
	}
}

// checkAll checks every running container; false when Docker could not be listed.
func (g *Guard) checkAll(ctx context.Context) bool {
	list, err := g.Docker.ListServices(ctx)
	if err != nil {
		if ctx.Err() == nil {
			g.Logf("docker: %v", err)
		}
		return false
	}
	for _, svc := range list {
		g.check(ctx, svc)
	}
	return true
}

// check sends one alert per open door of svc that is not allowed, snoozed or already sent.
func (g *Guard) check(ctx context.Context, svc model.Service) {
	if g.ReadFile != nil {
		scan.VerifyCompose(&svc, g.ReadFile)
	}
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
		if len(g.sent) > 10000 {
			g.sent = map[string]bool{} // removed containers pile up; worst case one repeat alert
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
			g.Logf("rate limit: alert for %s skipped, retried on the next check", svc.Name)
			continue
		}
		if err := g.alert(ctx, svc, f); err != nil {
			g.mu.Lock()
			delete(g.sent, key) // retried on the next start, reconnection or periodic check
			g.mu.Unlock()
			g.Logf("alert %s: %v", svc.Name, err)
		}
	}
}

// proposeFix shows the exact change to the compose file and asks a second time. The
// confirmation is a new signed button in a new message, so the first press alone can
// never write a file.
func (g *Guard) proposeFix(ctx context.Context, messageID int64, p actions.Pending) {
	t := texts[g.lang()]
	head := fmt.Sprintf("🥷 Kage · %s :%d\n", clip(p.Service), p.Port)
	changes, err := actions.PreviewFix(p.ComposeFile, map[string][]uint16{p.Service: {p.Port}})
	if err == nil && len(changes) == 0 {
		err = errors.New(t.noFix)
	}
	if err != nil {
		_ = g.Bot.EditMessage(ctx, g.ChatID, messageID, head+"✖ "+t.failed+": "+err.Error())
		return
	}
	group, err := actions.NewGroup()
	if err != nil {
		g.Logf("%v", err)
		return
	}
	p.Group = group
	keyboard, err := g.buttons(p, [][]actions.Kind{{actions.KindFixOK}})
	if err != nil {
		g.Logf("%v", err)
		return
	}
	diff := actions.Diff(clip(p.ComposeFile), changes)
	if _, err := g.Bot.SendMessage(ctx, g.ChatID, head+t.fixAsk+"\n\n"+diff+"\n"+t.fixThen+" "+clip(p.Service)+".", keyboard); err != nil {
		g.Logf("%v", err)
		return
	}
	_ = g.Bot.EditMessage(ctx, g.ChatID, messageID, head+t.fixShown)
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
	group, err := actions.NewGroup()
	if err != nil {
		return err
	}
	base := actions.Pending{Group: group, ContainerID: svc.ContainerID, ComposeFile: svc.ComposeFile, Service: svc.Name, RuleID: f.RuleID, Port: f.Port.HostPort, Proto: f.Port.Proto,
		Project: svc.ComposeProject, WorkDir: svc.ComposeWorkDir, Files: svc.ComposeFiles}
	// First row: act now. Second row: decide it is fine, or later.
	rows := [][]actions.Kind{{actions.KindStop}, {actions.KindSnooze}}
	if g.Exec.Doors != nil {
		rows[0] = append(rows[0], actions.KindClose)
	}
	if svc.ComposeFile != "" { // nothing stable to fix or allowlist for a plain docker run
		if g.Exec.Compose != nil {
			rows[0] = append(rows[0], actions.KindFix)
		}
		rows[1] = append([]actions.Kind{actions.KindAllow}, rows[1]...)
	}
	keyboard, err := g.buttons(base, rows)
	if err != nil {
		return err
	}
	_, err = g.Bot.SendMessage(ctx, g.ChatID, g.message(svc, f), keyboard)
	return err
}

func (g *Guard) buttons(base actions.Pending, rows [][]actions.Kind) ([][]telegram.Button, error) {
	t := texts[g.lang()]
	var out [][]telegram.Button
	for _, kinds := range rows {
		var row []telegram.Button
		for _, k := range kinds {
			p := base
			p.Kind = k
			data, err := g.Tokens.Issue(g.ChatID, p)
			if err != nil {
				return nil, err
			}
			row = append(row, telegram.Button{Text: t.button[k], Data: data})
		}
		out = append(out, row)
	}
	return out, nil
}

func (g *Guard) message(svc model.Service, f model.Finding) string {
	t := texts[g.lang()]
	lang := g.lang()
	where := clip(svc.ComposeFile)
	if where == "" {
		where = t.dockerRun
	}
	sev := strings.ToUpper(f.Severity)
	return fmt.Sprintf("🥷 Kage · %s · %s\n%s %s %s\n%s :%d · %s\n\n%s\n\n%s",
		clip(g.Host), g.Now().Format("15:04"), sev, f.RuleID, g.Rules.Text(f.RuleID, "title", lang, f.Vars),
		clip(svc.Name), f.Port.HostPort, where, g.Rules.Text(f.RuleID, "why", lang, f.Vars), t.expires)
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
		case !errors.Is(err, actions.ErrBadToken):
			msg = t.retry // could not record the press: nothing ran, the button still works
			g.Logf("button: %v", err)
		}
		_ = g.Bot.AnswerCallback(ctx, cb.ID, msg)
		if errors.Is(err, actions.ErrExpired) {
			_ = g.Bot.EditMessage(ctx, g.ChatID, cb.Message.MessageID, msg) // drop the dead buttons
		}
		// ErrUsed: the message already shows what was done; leave it as it is.
		return
	}
	// Telegram wants an answer within seconds; docker stop can take longer.
	_ = g.Bot.AnswerCallback(ctx, cb.ID, t.ok)
	if p.Kind == actions.KindFix {
		g.proposeFix(ctx, cb.Message.MessageID, p)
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
	if err := g.Bot.EditMessage(ctx, g.ChatID, cb.Message.MessageID, line); err != nil {
		g.Logf("%v", err)
	}
}

// clip shortens a name taken from container labels, which whoever starts the container
// controls: a 5000-character label would make every alert too long to send.
func clip(s string) string {
	r := []rune(s)
	if len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

type strs struct {
	button                                                                                      map[actions.Kind]string
	done                                                                                        map[actions.Kind]string
	dockerRun, expires, bad, expired, used, retry, failed, ok, noFix, fixAsk, fixThen, fixShown string
}

var texts = map[string]strs{
	"en": {
		button: map[actions.Kind]string{actions.KindStop: "🛑 Stop", actions.KindAllow: "✅ It's intended", actions.KindSnooze: "⏰ Tomorrow",
			actions.KindClose: "🔒 Close door", actions.KindFix: "🛠 Fix at the root", actions.KindFixOK: "✍ Write the fix"},
		done: map[actions.Kind]string{actions.KindStop: "Stopped.", actions.KindAllow: "Added to the allowlist. kage will not warn about it again.", actions.KindSnooze: "Snoozed until tomorrow.",
			actions.KindClose: "Door closed for IPv4: only this machine and your allowed networks reach it (IPv6 is not changed). Undo with sudo kagectl undo.",
			actions.KindFixOK: "Fixed: the port is bound to 127.0.0.1, a backup is next to the file and the service was recreated. Undo with kagectl undo."},
		noFix:     "the compose file has no port line kage can rewrite",
		fixAsk:    "This is the change to the compose file:",
		fixThen:   "Writing it keeps a backup and recreates",
		fixShown:  "Fix proposed below. Nothing is written until you confirm.",
		dockerRun: "started with docker run",
		expires:   "Buttons work for 10 minutes.",
		bad:       "Button not recognised.",
		expired:   "This button expired. Run kagectl scan for the current state.",
		used:      "This button was already used.",
		retry:     "Could not record the press. Nothing was done; try again.",
		failed:    "Failed",
		ok:        "Working on it",
	},
	"es": {
		button: map[actions.Kind]string{actions.KindStop: "🛑 Apagar", actions.KindAllow: "✅ Es intencionado", actions.KindSnooze: "⏰ Mañana",
			actions.KindClose: "🔒 Cerrar puerta", actions.KindFix: "🛠 Arreglar de raíz", actions.KindFixOK: "✍ Escribir el arreglo"},
		done: map[actions.Kind]string{actions.KindStop: "Apagado.", actions.KindAllow: "Añadido a la allowlist. kage no volverá a avisar de esto.", actions.KindSnooze: "Pospuesto hasta mañana.",
			actions.KindClose: "Puerta cerrada en IPv4: solo llegan esta máquina y tus redes permitidas (IPv6 no se toca). Deshazlo con sudo kagectl undo.",
			actions.KindFixOK: "Arreglado: el puerto está atado a 127.0.0.1, hay una copia junto al archivo y el servicio se ha recreado. Deshazlo con kagectl undo."},
		noFix:     "el compose no tiene una línea de puerto que kage sepa reescribir",
		fixAsk:    "Este es el cambio en el compose:",
		fixThen:   "Al escribirlo se guarda una copia y se recrea",
		fixShown:  "Arreglo propuesto abajo. No se escribe nada hasta que confirmes.",
		dockerRun: "arrancado con docker run",
		expires:   "Los botones funcionan durante 10 minutos.",
		bad:       "Botón no reconocido.",
		expired:   "Este botón ha caducado. Ejecuta kagectl scan para ver el estado actual.",
		used:      "Este botón ya se usó.",
		retry:     "No pude registrar la pulsación. No se hizo nada; prueba otra vez.",
		failed:    "Falló",
		ok:        "En marcha",
	},
}
