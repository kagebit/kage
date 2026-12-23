// The page's only script: copy buttons, the doors of the hero and the rules Kage's mood. Everything else is CSS.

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

// Rules Kage: takes the mood of the rule nearest the middle of the viewport. The list is sorted
// by severity, so scrolling it goes alert → warn → neutral. Without this script he stays alert.
const kage = document.querySelector<SVGElement>('.rules-kage');
const rules = [...document.querySelectorAll<HTMLElement>('.rule[data-mood]')];
// Set up when the browser is idle: the rules are far below the fold, so nothing is lost by waiting.
const later = (fn: () => void) => ('requestIdleCallback' in window ? requestIdleCallback(fn, { timeout: 2000 }) : setTimeout(fn, 200));
if (kage && rules.length) later(() => {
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
});

// The doors of the hero follow the terminal: fix shuts the four, undo opens them again and close door shuts only db,
// as in the recorded sessions. Pressing a door shuts or opens it until the terminal's next move.
const roomEl = document.querySelector<HTMLElement>('[data-room]');
const view = document.querySelector<HTMLElement>('.tview');
if (roomEl && view) {
  const doors = [...roomEl.querySelectorAll<HTMLButtonElement>('[data-door]')];
  const tally = roomEl.querySelector<HTMLElement>('[data-tally]')!;
  const hint = roomEl.querySelector<HTMLElement>('[data-hint]')!;
  const planned = doors.map(() => false);
  const shut = (i: number, on: boolean) => {
    doors[i].setAttribute('aria-pressed', String(on));
    roomEl.querySelector(`[data-beam="${doors[i].dataset.door}"]`)!.classList.toggle('off', on);
    const n = doors.filter((d) => d.getAttribute('aria-pressed') === 'false').length;
    tally.textContent = tally.dataset.tally!.replace('{n}', String(n)).replace('{total}', String(doors.length));
    hint.hidden = n === 0;
  };
  const follow = () => {
    const range = view.scrollHeight - view.clientHeight;
    const p = range > 1 ? view.scrollTop / range : 0; // the static stack does not scroll: every door stays open
    doors.forEach((d, i) => {
      const on = p < 0.6 ? p >= 0.4 + i * 0.03 : p < 0.78 ? p < 0.62 + i * 0.03 : p >= 0.8 && d.dataset.door === '3306';
      if (on !== planned[i]) shut(i, (planned[i] = on));
    });
  };
  view.addEventListener('scroll', follow, { passive: true });
  doors.forEach((d, i) => d.addEventListener('click', () => shut(i, d.getAttribute('aria-pressed') === 'false')));
  hint.hidden = false;
  follow();
}
