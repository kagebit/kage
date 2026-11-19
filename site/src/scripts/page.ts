// The page's only script: copy buttons and the rules Kage's mood. Everything else is CSS.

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
if (kage && rules.length) {
  const seen = new Set<HTMLElement>();
  const io = new IntersectionObserver(
    (entries) => {
      for (const e of entries) (e.isIntersecting ? seen.add : seen.delete).call(seen, e.target as HTMLElement);
      const first = rules.find((r) => seen.has(r));
      if (first) kage.dataset.mood = first.dataset.mood;
    },
    { rootMargin: '-45% 0px -45% 0px' },
  );
  for (const r of rules) io.observe(r);
}
