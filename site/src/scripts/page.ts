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

  // The one animated moment: Kage dashes to a door and it slides shut. Doors keep their element between
  // renders, so CSS can move their two leaves.
  const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const box = $('[data-doors]');
  const runner = $('[data-runner]');
  const stamp = $('[data-stamp]');
  const doors = new Map<string, HTMLButtonElement>();
  const fixes = new Map<string, Finding[]>();
  const dash = (door: HTMLElement) => {
    const puff = el('i', 'puff', '');
    puff.style.translate = runner.style.translate || '0px';
    puff.addEventListener('animationend', () => puff.remove());
    runner.before(puff);
    runner.style.translate = `${door.offsetLeft + (door.offsetWidth - runner.offsetWidth) / 2}px`;
  };

  const render = () => {
    const report = scan(area.value);
    const open = report.findings.filter((f) => !f.allowed);
    const grade = report.error ? '?' : report.grade;
    const changed = $('[data-grade]').textContent !== grade;
    $('[data-grade]').textContent = grade;
    stamp.dataset.g = grade;
    $('[data-score]').textContent = report.error ? t.broken! : t.score!.replace('{n}', String(report.score));
    const worst = open.some((f) => f.severity === 'critical') ? 'alert' : open.some((f) => f.severity === 'high') ? 'warn' : report.error || open.length ? 'neutral' : 'safe';
    $<SVGElement>('.check-kage').dataset.mood = worst;

    // One door per published port: its leaves stand open, light inside, while it answers on every interface.
    let moves = 0;
    const list = report.services.flatMap((s) =>
      s.ports.map((p, i) => {
        const key = `${s.name}|${i}|${p.containerPort}`;
        const lit = p.exposure !== 'loopback';
        const own = report.findings.filter((f) => f.autofix === 'bind_loopback' && f.service === s.name && p.range !== undefined && f.port?.range?.[0] === p.range[0]);
        fixes.set(key, own);
        let door = doors.get(key);
        if (!door) {
          door = el('button', 'door', '') as HTMLButtonElement;
          door.type = 'button';
          const plate = el('span', 'plate', '');
          plate.append(el('b', '', ''), el('span', '', ''));
          const frame = el('span', 'frame', '');
          frame.setAttribute('aria-hidden', 'true');
          frame.append(el('i', 'inside', ''), el('i', 'leaf l', ''), el('i', 'leaf r', ''));
          door.append(plate, frame, el('span', 'state', ''));
          door.addEventListener('click', () => apply(fixes.get(key) ?? []));
          doors.set(key, door);
        }
        door.disabled = !(lit && own.length);
        door.querySelector('.plate b')!.textContent = `:${p.hostPort || p.containerPort}`;
        door.querySelector('.plate span')!.textContent = s.name;
        return { key, door, lit };
      }),
    );
    for (const [key, door] of doors) if (!list.some((d) => d.key === key)) doors.delete(key), door.remove();
    if (list.some((d, i) => box.children[i] !== d.door)) box.replaceChildren(...list.map((d) => d.door));
    for (const { door, lit } of list) {
      if (door.dataset.lit === String(lit)) continue;
      const known = door.dataset.lit !== undefined;
      door.dataset.lit = String(lit);
      // the word changes with the leaves, not before them
      const paint = () => {
        const open = door.dataset.lit === 'true';
        door.classList.toggle('lit', open);
        door.querySelector('.state')!.textContent = open ? t.open! : t.closed!;
      };
      if (calm) paint();
      else if (known && !lit) {
        const at = moves++ * 340;
        setTimeout(() => dash(door), at);
        setTimeout(paint, at + 260);
      } else setTimeout(paint, 120 + moves++ * 140);
    }
    // the grade lands like a seal once the doors are done
    if (changed && !calm) {
      stamp.animate(
        [{ opacity: 0, scale: '2.2', rotate: '-18deg' }, { opacity: 1, scale: '1', rotate: '-5deg' }],
        { duration: 420, delay: moves * 200, easing: 'cubic-bezier(0.2, 1.3, 0.4, 1)', fill: 'backwards' },
      );
    }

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
    fixBtn.hidden = !report.findings.some((f) => f.autofix === 'bind_loopback' && f.port?.range);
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
