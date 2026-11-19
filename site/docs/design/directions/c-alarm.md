# Direction C · Alarm

**Idea:** the page is the alarm. It opens scarf-red with Kage in `alert`, and calms down as you scroll through fix (green), undo (amber) and close door (night).

Mockup: `c-alarm.html` · screenshots `c-375.png`, `c-1280.png`.

## Principles
1. **Colour is the state.** The full-bleed field is the grade: red while doors are open, green once they are bound, amber for the undo, night for the closed door. Always with a word next to it.
2. **Poster, not dashboard.** One giant condensed word per phase (GRADE F · BOUND · UNDONE · CLOSED) and one plain sentence.
3. **The terminal is an ink slab.** Black, square-ish (8 px), always on top, labels as solid chips.
4. **Kage is cropped by the page.** Too big to fit: only its head and eyes come into the field, from below.
5. **Calm by the end.** The scroll ends on night with Kage happy; the rules section stays on night.

## Palette
| Role | Hex | Text on it |
|---|---|---|
| Scan field | `#FF3B5C` | ink `#0B0B10` 5.6:1 |
| Fix field | `#22C55E` | ink 8.6:1 |
| Undo field | `#F5B700` | ink 10.9:1 |
| Door field / rules | `#141B3D` | paper 14.6:1, secondary `#C3C9EA` 10.3:1 |
| Terminal | `#0B0B10` | paper, secondary `#A9A6B8` 8.3:1 |

## Type
Archivo (OFL, width axis at 62 %, weight 800) for the poster words and rule ids · Geist for sentences · Geist Mono for output. **Archivo is not in BRAND.md**: choosing C means a recorded change to the closed font list. With Space Grotesk instead, the poster loses its condensed shape.

## How Kage participates
- 1280: 600 px, cropped by the bottom-right edge of the viewport; eyes and rim switch with the phase.
- 375: 300 px, cropped bottom-right under the poster word.
- Rules: Kage sticky beside the list, mood follows severity (alert → warn → neutral).

## Terminal-first hero
- **1280:** header, then the terminal (58 vw) on the left from the top; the poster word and sentence on the right; Kage below them.
- **375:** terminal first (52 svh), poster word 84 px under it, Kage cropped bottom-right.

## Motion
- The field colour and text colour are scroll-driven (`animation-timeline` on the sticky stage), switching in steps, not fading: a state change should look like one.
- Sessions, labels and Kage as in A and B.
- Fallback and reduced motion: red field, scan headline, sessions stacked, Kage static.

## Self-critique (against this direction)
- Round 1: **7/10.** Kage too low (big empty red band), body text ink on night in the rules area (detector: 1.2:1), grey secondary text on navy.
- Round 2: **8.5/10.** Kage moved up and enlarged, body colour fixed, secondary re-tinted.
- Remaining risk: BRAND.md says "sin alarmismo". A red full screen is the strongest image of the three, but it is literally an alarm. It works only because it resolves to calm within one scroll; if the owner reads it as alarmist, A is the safer choice.
