// The page's only script: copy buttons, the current tab and the compose checker.
import { scan } from '../engine/scan';
import { fixCompose } from '../engine/fix';
import { ruleText, type Lang } from '../engine/rules';
import type { Finding } from '../engine/types';

for (const btn of document.querySelectorAll<HTMLButtonElement>('[data-copy]')) {
  const text = btn.querySelector<HTMLElement>('[data-copy-text]')!;
  const idle = text.textContent ?? '';
  let timer = 0;
  btn.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(btn.dataset.copy ?? '');
    } catch {
      // No clipboard (insecure origin or denied): select the command so Ctrl+C works.
      const code = btn.parentElement?.querySelector('code');
      if (code) getSelection()?.selectAllChildren(code);
      return;
    }
    text.textContent = btn.dataset.copied ?? idle;
    btn.dataset.state = 'copied';
    clearTimeout(timer);
    timer = window.setTimeout(() => {
      text.textContent = idle;
      delete btn.dataset.state;
    }, 1600);
  });
}

// Which place the rail marks as current (the panels themselves switch with CSS).
const links = [...document.querySelectorAll<HTMLAnchorElement>('.rail a[href^="#"]')];
const current = () => {
  const panel = location.hash ? document.getElementById(location.hash.slice(1))?.closest('.panel') : null;
  const id = panel?.id ?? 'check';
  for (const a of links) {
    if (a.hash === `#${id}`) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  }
};
addEventListener('hashchange', current);
current();

const root = document.querySelector<HTMLElement>('#check');
if (root) {
  const t = JSON.parse(root.dataset.t!) as Record<string, string>;
  const lang = root.dataset.lang as Lang;
  const $ = <E extends Element = HTMLElement>(s: string) => root.querySelector<E>(s)!;
  const area = $<HTMLTextAreaElement>('textarea');
  const fixBtn = $<HTMLButtonElement>('[data-fix]');
  const undoBtn = $<HTMLButtonElement>('[data-undo]');
  const history: string[] = [];
  const el = (tag: string, cls: string, text: string) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    e.textContent = text;
    return e;
  };
  const sev = { critical: 'CRIT', high: 'HIGH', medium: 'MED', low: 'LOW' } as Record<string, string>;
  const apply = (findings: Finding[]) => {
    const report = scan(area.value);
    const { fixed } = fixCompose(area.value, { ...report, findings });
    if (fixed === area.value) return;
    history.push(area.value);
    area.value = fixed;
    render();
  };

  const render = () => {
    const report = scan(area.value);
    const open = report.findings.filter((f) => !f.allowed);
    $('[data-grade]').textContent = report.error ? '?' : report.grade;
    $('[data-score]').textContent = report.error ? t.broken! : t.score!.replace('{n}', String(report.score));
    const worst = open.some((f) => f.severity === 'critical') ? 'alert' : open.some((f) => f.severity === 'high') ? 'warn' : report.error || open.length ? 'neutral' : 'safe';
    $<SVGElement>('.check-kage').dataset.mood = worst;

    // One door per published port: lit while it answers on every interface.
    $('[data-doors]').replaceChildren(
      ...report.services.flatMap((s) =>
        s.ports.map((p) => {
          const lit = p.exposure !== 'loopback';
          const own = report.findings.filter((f) => f.autofix === 'bind_loopback' && f.service === s.name && f.port?.range?.[0] === p.range?.[0]);
          const door = el('button', lit ? 'door lit' : 'door', '') as HTMLButtonElement;
          door.type = 'button';
          door.disabled = !(lit && own.length);
          door.append(el('b', '', `:${p.hostPort || p.containerPort}`), el('span', '', s.name), el('span', '', lit ? t.open! : t.closed!));
          door.addEventListener('click', () => apply(own));
          return door;
        }),
      ),
    );

    $('[data-findings]').replaceChildren(
      ...(open.length || report.error
        ? open.map((f) => {
            const vars = { service: f.service, ...f.vars };
            const li = document.createElement('li');
            const h = document.createElement('h3');
            h.append(el('span', `sevw ${sev[f.severity]}`, sev[f.severity] ?? f.severity), `${f.ruleID} · ${ruleText(f.ruleID, 'title', lang, vars)} (${f.service})`);
            li.append(h, el('p', '', ruleText(f.ruleID, 'fix', lang, vars).replaceAll('`', '')));
            return li;
          })
        : [el('li', 'clean', t.clean!)]),
    );
    fixBtn.hidden = !report.findings.some((f) => f.autofix === 'bind_loopback');
    undoBtn.hidden = !history.length;
  };

  fixBtn.addEventListener('click', () => apply(scan(area.value).findings));
  undoBtn.addEventListener('click', () => {
    area.value = history.pop() ?? area.value;
    render();
  });
  area.addEventListener('input', () => {
    history.length = 0;
    render();
  });
  render();
}

// Rules Kage takes the mood of the rule nearest the middle of the screen (sorted by severity).
const kage = document.querySelector<SVGElement>('.rules-kage');
const rules = [...document.querySelectorAll<HTMLElement>('.rule[data-mood]')];
if (kage && rules.length) {
  const seen = new Set<HTMLElement>();
  const io = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        if (e.isIntersecting) seen.add(e.target as HTMLElement);
        else seen.delete(e.target as HTMLElement);
      }
      const first = rules.find((r) => seen.has(r));
      if (first) kage.dataset.mood = first.dataset.mood;
    },
    { rootMargin: '-45% 0px -45% 0px' },
  );
  for (const r of rules) io.observe(r);
}
