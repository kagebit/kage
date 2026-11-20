# Direction B · Margin notes

**Idea:** the real output on the left, Kage in the margin explaining it in plain words, like a friend reading your terminal over your shoulder.

Mockup: `b-margin-notes.html` · screenshots `b-375.png`, `b-1280.png`.

## Principles
1. **Two voices.** The terminal speaks exactly as kage prints it; the margin says what it means in one sentence. Never mix them.
2. **Light, cold, unglamorous.** A concrete grey-white wall (`#E9ECEF`), not cream, and no violet accent. The only light page among the kagebit sites.
3. **The terminal bleeds off the left edge.** No window chrome, no rounded card: it is a slab of the page, not a screenshot.
4. **Ink notes, coloured headlines.** Note headlines use the `-ink` variants (danger, ok, warn) from BRAND.md; body stays ink-soft.
5. **Kage points, not floats.** A ruled leader line joins each note to the terminal; Kage sits on that line and changes face with it.

## Palette
| Role | Hex |
|---|---|
| Page | `#E9ECEF` |
| Text | `#0B0B10` (16.6:1) |
| Secondary | `#4A4A57` (7.4:1) |
| Danger note | `#C8102E` (5.0:1) |
| Fix note | `#166534` (6.0:1) |
| Undo note | `#8A6100` (4.7:1) |
| Terminal | `#0B0B10` with `#F4EFE6`, scarf, safe, warn as in the CLI |
| Kage rim only | `#7C5CFF` |

## Type (OFL, inside BRAND.md)
Geist 800 as the display voice (tight, −0.035em), Geist for notes and body, Geist Mono only for output and rule ids. Space Grotesk is left out on purpose: the n8n demo already uses it as its display face.

## How Kage participates
- 1280: 300 px in the margin, on the leader line. The note under it changes with the session: "Grade F." → "Four ports, bound to 127.0.0.1." → "Put back, on purpose." → "Door closed in DOCKER-USER." (the last one says it comes from the tests).
- 375: a fixed band under the terminal, Kage 156 px next to the current note.
- Rules: Kage sticky in the margin next to the scoring rule (critical 25, high 12, medium 6, low 2); mood follows the severity in view. On 375 it shrinks into a sticky bar.

## Terminal-first hero
- **1280:** header, then the terminal fills 7/12 of the width and the whole height; the margin holds the headline ("What kage found, in plain words."), Kage and the note.
- **375:** headline 24 px, terminal full width, Kage band at the bottom of the first screen (sized so the band is visible at 812 px).

## Motion
- Same CSS scroll timeline as the other directions (sticky stage, four phases); here the margin note cross-cuts with the terminal session.
- Rules rows enter with `view()`.
- Fallback and reduced motion: sessions stacked, the scan note only, Kage static.

## Self-critique (against this direction)
- Round 1: **6.5/10.** Session labels crammed together, a static "Grade F" headline contradicted the fix and undo phases, Kage 116 px and pushed below the fold on mobile, rule titles squeezed into a 44 px column on mobile.
- Round 2: **8/10.** Label spacing, neutral headline, Kage 156 px inside the first screen, rule grid fixed, leader line attached to the note.
- Remaining risk: Kage is the smallest of the three here; the direction depends on the notes being genuinely useful copy.
