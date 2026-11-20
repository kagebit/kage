# Direction A · Shadow

**Idea:** "kage" means shadow, so Kage *is* the shadow behind your terminal: a huge silhouette half hidden by the terminal window, reacting to every block of real output.

Mockup: `a-shadow.html` · screenshots `a-375.png`, `a-1280.png`.

## Principles
1. **The terminal is the hero, Kage is its shadow.** No marketing block above the fold: one sentence, then the real output.
2. **Night, not black.** `--night` navy as the page, a deeper navy for the terminal. Separates kage from the near-black sisters.
3. **Red means a door is open, green means a fix.** The scarf colour is the only accent; violet lives only in Kage's rim.
4. **Only what exists.** Every line in the terminal comes from `src/fixtures/terminal.txt`; each session says where it came from.
5. **Kage reacts, never decorates.** Its eyes and rim change with the session on screen and with the severity of the rule in view.

## Palette
| Role | Hex |
|---|---|
| Page | `#141B3D` (`--night`) |
| Terminal | `#0D1230` |
| Text | `#F4EFE6` (16.0:1 on terminal) |
| Secondary text (tinted, not grey) | `#B4BBE0` (9.7:1 on terminal, 8.9:1 on page) |
| Danger / open door | `#FF3B5C` (5.3:1 on terminal) |
| Fix / safe | `#22C55E` (8.0:1 on terminal) |
| Warning | `#F5B700` |
| Kage rim only | `#7C5CFF` |

## Type (all OFL, all in BRAND.md)
Space Grotesk 500 for headings · Geist for body · Geist Mono only for real terminal output and rule ids.

## How Kage participates
- Hero: 660 px wide at 1280, sitting behind the terminal's right edge; on 375 px it peeks over the terminal's top edge (eyes and scarf visible, body hidden behind the window).
- State follows the story: `alert` (red rim, big eyes) during scan → `safe` (arc eyes) during fix → `warn` (sweat drop) during undo → `safe` during close door. Blinks and floats (4 px, 2.4 s) as in KAGE_CHARACTER.md.
- Rules: a second Kage sits sticky beside the list; the list is sorted by severity, so its mood goes alert → warn → neutral as you scroll through it.

## Terminal-first hero
- **1280:** one-line headline (40 px), terminal 760 px wide with session labels (`kage scan · kage fix · kage undo · close door`) in its title bar, source caption pinned at the bottom of the window.
- **375:** headline 28 px in 4 short lines, Kage peeking from the right, terminal full width (11.5 px mono, wrapped lines, finding details indented 2ch).

## Motion
- Load: scan lines appear in order (38 ms per line, CSS only, no JS).
- Scroll-driven (`animation-timeline: view()` on a 420vh section with a sticky stage): scan output scrolls inside the window, then fix, undo and close door replace it; the active label underlines; Kage changes state.
- Rules: each row rises in with `animation-timeline: view()`; Kage's mood follows the list.
- Fallback (`@supports` fails): all four sessions are stacked as static blocks, each with its caption; Kage stays in `alert`.
- `prefers-reduced-motion`: same static stack, no float, no blink, no load-in.

## Self-critique (impeccable rubric, against this direction)
- Round 1: **6/10.** Blank lines doubled between output lines (newline + block spans), caption overlapped the output, the sticky stage did not stick (a `position: relative` override), headline claimed "to the internet" (not proven by the output).
- Round 2: **8.5/10.** Fixed all four; headline now "This compose file left four doors open." (four ports bound in `kage fix`). Muted text re-tinted from the navy after the detector flagged grey-on-colour.
- Remaining risk: dark page with a terminal is still the sisters' territory; the difference rests on navy + a huge Kage, so it must stay huge in production.
