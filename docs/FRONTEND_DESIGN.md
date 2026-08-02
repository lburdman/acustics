# Frontend design plan — Room Acoustics

Status: **design specification, not yet implemented.** This document replaces the
current `web/` UI (541 lines, plain HTML/CSS/JS). It is written to be built from
directly: every colour, size, string and state is decided here. Where a decision
contradicts an existing ADR, that is called out in §7 with the ADR that must be
written before the code lands.

---

## 1. Subject and job

This page is for one person: someone with a real rectangular room — a home
studio, a listening room, a spare bedroom with monitors in it — who suspects the
room is lying to them and wants to know where and by how much. They are not an
acoustician; they are technical enough to read a number. The page has a single
job: **show what this room does to sound, and how treatment changes it.** It
does that by drawing the room, putting the room's own standing wave inside it,
letting the wave ring and die at the room's actual decay rate, and then showing
the two readings that follow — the modal peaks below the Schröder frequency and
the reverberation time above it. Everything on the page is computed by the Go
core and fetched over the existing API. Nothing is illustrated.

---

## 2. Design plan

### 2.1 Colour

Six tokens. The governing rule: **inside the visualisations, saturated colour
only ever means pressure.** Nothing else on the page is allowed to be bronze or
ultramarine, so when the user sees those hues they know they are looking at a
physical quantity and not at UI chrome.

| Token | Hex | Role |
|---|---|---|
| `--limewash` | `#D7DEDA` | Page ground, and the 3D stage background. **This colour is the zero of the pressure scale.** A node is not drawn dim — it dissolves into the page. |
| `--plaster` | `#EAEFEC` | Raised surfaces: control panels, tables, cards. Lighter than the ground, so panels read as sheets laid on a wall rather than holes cut into it. |
| `--graphite` | `#171D1E` | All text, all rules, the room's wireframe, axis lines, tick marks. 12.5:1 on limewash, 14.7:1 on plaster. |
| `--bronze` | `#A8630A` | **Positive pressure (compression).** 3.4:1 against limewash. Outside the stage it is the single attention colour: the active control accent and the error rule. |
| `--ultramarine` | `#4F4CD6` | **Negative pressure (rarefaction).** 4.6:1 against limewash. Used for nothing else, anywhere. |
| `--oxide` | `#8E2230` | Errors only: a 3px left rule and the error heading. 7.5:1 on plaster. Never a fill. |

Derived values the implementer will need, all as tokens:
`--graphite-12: rgba(23,29,30,.12)` (rules, floor grid), `--graphite-24`
(ghost curve, disabled controls), `--graphite-72` (secondary text — **5.7:1 on
limewash; do not lighten it**, `.56` looks right and measures 3.6:1, which fails),
`--focus: #171D1E` with a `--focus-halo: #EAEFEC`.

Every ratio above was computed, not estimated. The two pressure poles clear 3:1
against the ground, which is the floor for meaningful non-text graphics.

**Why this is not one of the three AI defaults.**

- Not *cream + high-contrast serif + terracotta*: the ground is a **cool
  grey-green limewash**, not warm cream (`#D7DEDA` sits at hue ≈ 156°, chroma
  near zero and biased green-blue; cream sits ≈ 45° and warm). There is no serif
  anywhere on the page. The warm pole is a dark **bronze/ochre** used as a data
  encoding, never as a decorative accent, and it is paired with an equally loud
  cool pole — a diverging axis, not a single warm accent.
- Not *near-black + one acid accent*: the page is light. There is no dark mode
  and no glow. I tried the dark version first and killed it on arithmetic — see
  §6.
- Not *broadsheet with hairlines and zero radius*: structure is carried by
  **fills and elevation** (plaster panels on a limewash ground), not by hairline
  rules; radii are 3px on controls and 10px on panels; the layout is an
  asymmetric two-column workbench, not dense justified columns.

Colour is never the only channel: pressure sign is also stated in text in the
legend and the mode readout; overlapping modes are marked with a bracket and a
label, not a tint; mode type is marked with a tick whose thickness encodes its
energy weight.

### 2.2 Type

Three roles, three families, self-hosted as `woff2` in `web/fonts/` (latin
subset, `font-display: swap`, four files, ~130 KB total). No build step, no CDN
— the server already serves `web/` statically and must keep working offline.

| Role | Family | Stack | Used for |
|---|---|---|---|
| Display | **Big Shoulders Display** 700/800 | `"Big Shoulders Display", "Arial Narrow", "Haettenschweiler", Impact, sans-serif` | The H1, section H2s, the Schröder band label. Nothing else. |
| Body | **Archivo** 400/500/600 | `Archivo, "Helvetica Neue", Helvetica, Arial, sans-serif` | Prose, control labels, buttons, hints, errors. |
| Data | **IBM Plex Mono** 400/500/600 | `"IBM Plex Mono", "SF Mono", "Cascadia Mono", Consolas, monospace` | Every number, unit, mode index, frequency, coefficient, area, and all eyebrow labels. `font-variant-numeric: tabular-nums slashed-zero`. |

**Why these.** Big Shoulders Display is a condensed, engineered signage face —
tall and narrow, drawn for wayfinding. It is the typographic equivalent of a
room's vertical section, it holds up at 116px where a normal grotesque goes
flabby, and it is emphatically not the Playfair/Instrument-Serif reflex. Archivo
is a workmanlike grotesque with a large x-height that stays readable at 14px on
a mid-light ground; it is normal-width, so it sets up maximum contrast against
the condensed display face. IBM Plex Mono is deliberately the pragmatic choice
and I am naming it as such: this page is a wall of frequencies and absorption
coefficients, seven-column tables have to align, and Plex Mono has real tabular
figures, a slashed zero and unambiguous `1`/`7`. A novelty mono would break the
tables. Personality is spent on the display face; the data face is spent on
being right.

**One typographic law: the display face never sets a number.** Every numeral on
the page, from `2.823 s` to the axis ticks, is IBM Plex Mono. This is what keeps
"shouting" and "measuring" visually separate.

**Scale** (root 16px). A quiet ≈1.22 ratio through the text range and a violent
jump to display — the page is either speaking or shouting, with nothing in
between.

```
--t-eyebrow  11px / 1.2   Plex Mono 500, uppercase, tracking +0.14em
--t-micro    12px / 1.4   Plex Mono 400
--t-small    14px / 1.5   Archivo 400
--t-body     16px / 1.55  Archivo 400
--t-lead     19px / 1.5   Archivo 400
--t-h3       20px / 1.3   Archivo 600
--t-h2       34px / 1.0   Big Shoulders 700, uppercase, tracking +0.01em
--t-h1       clamp(52px, 8.5vw, 116px) / 0.86  Big Shoulders 800, tracking -0.015em
--t-num      15px / 1.4   Plex Mono 400   (tables)
--t-num-lg   26px / 1.1   Plex Mono 500   (per-band RT60, mode frequency)
--t-num-xl   56px / 0.95  Plex Mono 500   (RT_mid, the Schröder value)
```

**Space** (4px base): `4 8 12 16 24 32 48 72 112`.
**Radius**: `--r-control: 3px`, `--r-panel: 10px`, stage: none.
**Elevation**: exactly one shadow, on panels:
`inset 0 1px 0 rgba(255,255,255,.55), 0 1px 2px rgba(23,29,30,.08)`. No other
element casts a shadow.

### 2.3 Layout

The page is a **workbench above a reading**. The upper half is a two-column
workbench: the 3D stage sticky on the left at full viewport height, the controls
scrolling on the right. The room stays visible the entire time you are editing
it — change a material and you watch the decay change, which is the only reason
this page exists. The lower half breaks out to full width and is organised by
**frequency, running down the page**: the modal zone first (low frequency),
then the Schröder boundary as a full-width rule carrying its own value, then the
statistical zone (high frequency).

**Structural device.** There is no decorative numbering. Instead, every section
eyebrow names the physical model in force and its domain of validity, with live
values:

```
GEOMETRY · exact
ABSORPTION · catalog v2 · 46 materials
MODAL MODEL · valid below 728 Hz
STATISTICAL MODEL · valid above 728 Hz
```

Those two numbers move when you treat the room — the PRD §B2 optimal treatment
drops this room's Schröder frequency from 728 Hz to 290 Hz (RT_mid 2.823 s →
0.448 s) — so the eyebrows teach the two-regime
split (ADR 0002) by changing under the user's hand. That is the one thing this
page's structure must encode, and it encodes it four times without a word of
explanation.

Breakpoints: `≥1180px` two-column workbench (stage 58% / rail 42%, page max
1600px, rail max 560px); `760–1179px` single column, stage sticky at the top at
55vh; `<760px` single column, stage sticky at 46vh.

#### Desktop wireframe (≥1180px)

```
┌────────────────────────────────────────────────────────────────────────────────┐
│ ROOM ACOUSTICS                      catalog v2 · c 343.0 m/s · updated 12:04 ⟳ │
├───────────────────────────────────────────────┬────────────────────────────────┤
│  (sticky, 100vh, background = --limewash)     │ GEOMETRY · exact               │
│                                               │                                │
│              ╱──────────────────╲             │ SEE WHAT                       │
│            ╱                      ╲           │ YOUR ROOM                      │
│          ╱                          ╲         │ DOES TO SOUND.                 │
│         │  ·  ∙∙∙   ····   ∙∙∙   ·  │         │                                │
│         │ ∙∙∙ ▪▪▪▪ ∙∙∙∙∙∙ ▪▪▪▪ ∙∙∙  │         │ Enter the dimensions, choose   │
│         │  ·  ∙∙∙   ····   ∙∙∙   ·  │  ← the  │ what the surfaces are made of, │
│         │ ▓▓▓                 ▒▒▒▒▒ │ lattice │ and watch the room's own       │
│          ╲ door           window   ╱          │ resonances build and die.      │
│            ╲    A    B    C    D ╱            │ Everything here is computed.   │
│              ╲──────────────────╱             │                                │
│                                               │ ── Dimensions ──────────────── │
│  −1 ▐▬▬▬▬▬▬▬▬▬▬▬▬▬▬▬▬▬▬▬▌ +1                  │ Length Lx  [ 3.00 ] m          │
│  fixed scale — never rescaled to the field    │ Width  Ly  [ 2.70 ] m          │
│                                               │ Height Lz  [ 2.63 ] m          │
│  MODE 0 1 0 · 63.52 Hz · axial                │ Modal ceiling [ 300 ] Hz       │
│  Rings 2.48 s · τ 179 ms · Δf 0.89 Hz †       │                                │
│  [ ⏸ Pause ]  [ ↺ Strike again ]              │ ── Openings ────────────────── │
│                                               │ Door · 0.62 × 2.00 m           │
│                                               │  Wall [A ▾]                    │
│                                               │  From the left ▬▬▬●▬▬  1.19 m  │
│                                               │  Sill height   ●▬▬▬▬▬  0.00 m  │
│                                               │  [ Remove ]                    │
│                                               │ Window · 1.82 × 1.20 m         │
│                                               │  Wall [B ▾] …                  │
│                                               │ [ + Add a door ] [ + Add a     │
│                                               │                    window ]    │
│                                               │ Position is drawn, not         │
│                                               │ modelled: absorption depends   │
│                                               │ on an opening's area, not on   │
│                                               │ where it sits.                 │
│                                               │                                │
│                                               │ ABSORPTION · catalog v2 · 46   │
│                                               │ ── Surfaces ────────────────── │
│                                               │ FLOOR          Lx·Ly  8.10 m²  │
│                                               │  [ Thin carpet          ▾ ]    │
│                                               │  Coverage ▬▬▬▬▬▬● 100%  8.10 m²│
│                                               │ CEILING        Lx·Ly  8.10 m²  │
│                                               │  [ Mineral wool 50 mm   ▾ ]    │
│                                               │  Coverage ▬▬●▬▬▬▬  31%  2.50 m²│
│                                               │  5.60 m² stays painted concrete│
│                                               │ WALL A   Lx·Lz − 1.24  6.65 m² │
│                                               │  [ Keep painted concrete ▾ ]   │
│                                               │ …                              │
└───────────────────────────────────────────────┴────────────────────────────────┘
┌────────────────────────────────────────────────────────────────────────────────┐
│ MODAL MODEL · valid below 728 Hz                                               │
│ WHAT RESONATES                                                                 │
│                                                                                │
│ ┌───────────────────────────┐ ┌──────────────────────────────────────────────┐ │
│ │ 92 modes below 300 Hz     │ │ dB                                           │ │
│ │ 13 axial · 42 tang · 37 ob│ │ +12┤          ╱╲                             │ │
│ │                           │ │    │         ╱  ╲      ╱╲    ╱╲              │ │
│ │ ┃ 1 0 0  57.17 axial 1.00 │ │   0┤╌╌╌╌╌╌╌╌╱╌╌╌╌╲╌╌╌╌╱╌╌╲╌╌╱╌╌╲╌╌╌╌╌╌╌╌╌    │ │
│ │┌┃ 0 1 0  63.52 axial 1.00 │ │    │ ····· ghost = untreated ·····            │ │
│ │└┃ 0 0 1  65.21 axial 1.00 │ │ −24┤                        ▏f_s             │ │
│ │  Δ 2.7% → one peak        │ │    └──20────50────100───200──┴300 Hz         │ │
│ │ ┃ 1 1 0  85.46 tang. 0.50 │ │ Peak width Δf = 2.2 / RT60 in that band.     │ │
│ │ ▏ 1 0 1  86.72 tang. 0.50 │ │ Absorb the bass and the peaks widen and merge│ │
│ │ … scrolls, header sticky  │ └──────────────────────────────────────────────┘ │
│ └───────────────────────────┘                                                  │
└────────────────────────────────────────────────────────────────────────────────┘
════════════════════════════════ f_s = 728 Hz ═══════════════════════ 290 Hz ════
  Below this line the room is a handful of separate resonances you hear one at
  a time. Above it, it is a single decay time. The two are never blended.
┌────────────────────────────────────────────────────────────────────────────────┐
│ STATISTICAL MODEL · valid above 728 Hz                                         │
│ HOW LONG IT RINGS                                                              │
│                                                                                │
│   2.823 s          2.785 s        V 21.303 m³   S 46.182 m²                    │
│   Sabine RT_mid    Eyring RT_mid                                               │
│                                                                                │
│   band       125     250     500      1k      2k      4k                       │
│   Sabine    2.51    3.13    2.55    2.82    3.10    2.33                       │
│             ▬▬▬▬▬   ▬▬▬▬▬▬  ▬▬▬▬▬   ▬▬▬▬▬▬  ▬▬▬▬▬▬  ▬▬▬▬                       │
│   Eyring    2.48    3.09    2.51    2.79    3.06    2.30                       │
│             ▬▬▬▬▬   ▬▬▬▬▬▬  ▬▬▬▬▬   ▬▬▬▬▬   ▬▬▬▬▬▬  ▬▬▬▬                       │
│                                                                                │
│   Ratios 1.000 : 1.027 : 1.141 — OUTSIDE the Bolt envelope: the dimensions     │
│   are too close to each other, so modes pile up.                               │
└────────────────────────────────────────────────────────────────────────────────┘
  Catalog v2 · c = 343.0 m/s · Sabine and Eyring computed separately, never blended.
```

#### Mobile wireframe (<760px)

```
┌──────────────────────────────┐
│ ROOM ACOUSTICS          ⟳    │
├──────────────────────────────┤
│ (sticky, 46vh)               │
│      ╱────────────╲          │
│    │ ·  ∙∙∙  ····  │         │
│    │ ∙∙ ▪▪▪▪ ∙∙∙∙  │         │
│     ╲ ▓door  ▒win ╱          │
│       ╲──────────╱           │
│ −1 ▐▬▬▬▬▬▬▬▬▬▌ +1 fixed      │
│ 0 1 0 · 63.52 Hz · axial     │
│ [⏸] [↺]                      │
├──────────────────────────────┤
│ GEOMETRY · exact             │
│ SEE WHAT                     │
│ YOUR ROOM                    │
│ DOES TO SOUND.               │
│ Enter the dimensions…        │
│                              │
│ Lx [ 3.00 ] m                │
│ Ly [ 2.70 ] m                │
│ Lz [ 2.63 ] m                │
│ Modal ceiling [ 300 ] Hz     │
│                              │
│ ── Openings ───────────────  │
│ Door · 0.62 × 2.00 · Wall A  │
│  From the left ▬▬●▬ 1.19 m   │
│  Sill          ●▬▬▬ 0.00 m   │
│ [ + Add a door ]             │
│ [ + Add a window ]           │
│                              │
│ ABSORPTION · catalog v2      │
│ FLOOR         Lx·Ly 8.10 m²  │
│ [ Thin carpet           ▾ ]  │
│ Coverage ▬▬▬▬▬● 100%         │
│ CEILING       Lx·Ly 8.10 m²  │
│ …                            │
├──────────────────────────────┤
│ MODAL MODEL · below 728 Hz   │
│ WHAT RESONATES               │
│  dB                          │
│  +12┤   ╱╲    ╱╲             │
│    0┤╌╌╱╌╌╲╌╌╱╌╌╲╌╌╌╌        │
│  −24┤                        │
│     └20──100────300 Hz       │
│                              │
│ 92 modes below 300 Hz        │
│ ┃ 1 0 0  57.17 axial         │
│┌┃ 0 1 0  63.52 axial         │
│└┃ 0 0 1  65.21 axial         │
│  Δ 2.7% → one peak           │
│ … (table scrolls in place)   │
├──────────────────────────────┤
│ ═══════ f_s = 728 Hz ══════  │
│ Below: separate resonances.  │
│ Above: one decay time.       │
├──────────────────────────────┤
│ STATISTICAL · above 728 Hz   │
│ HOW LONG IT RINGS            │
│  2.823 s  Sabine RT_mid      │
│  2.785 s  Eyring RT_mid      │
│                              │
│  125 Hz   2.51 / 2.48        │
│  250 Hz   3.13 / 3.09        │
│  500 Hz   2.55 / 2.51        │
│  1 kHz    2.82 / 2.79        │
│  2 kHz    3.10 / 3.06        │
│  4 kHz    2.33 / 2.30        │
│           Sabine / Eyring    │
└──────────────────────────────┘
```

On mobile the RT60 table transposes to one row per band (a 7-column table cannot
be read at 360px, and horizontal scroll on the primary reading is unacceptable).
The mode list keeps its four columns — mono digits fit — and scrolls internally
with a sticky header.

### 2.4 Signature

**The lattice.** The room is drawn as a bare graphite wireframe standing on a
limewash page, and the air inside it is sampled on a lattice of a few thousand
points. Each point's *size* is that point's standing-wave amplitude and each
point's *colour* is its instantaneous pressure, swinging bronze → limewash →
ultramarine and back. Where the mode has a node the points shrink to nothing, so
the nodal planes appear as **empty sheets carved through the lattice** — you can
see, in three dimensions, the places in your own room where that frequency does
not exist. Then it decays: the whole lattice fades at the room's real rate, and
because the page ground *is* the zero of the pressure scale, silence is not a
dark screen — **the drawing erases itself back to blank plaster.**

This belongs to this subject and no other. A standing wave is the one thing in
acoustics that is spatially fixed and temporally alive, and the lattice is the
only representation that shows both at once: the fixed pattern in the sizes, the
oscillation in the colour, the decay in the whole thing going away. It is also
the payoff: treat the room and the same lattice dies six times faster in front
of you.

**The risk I am taking, and the justification.** Every 3D acoustics viewer in
existence is dark-mode with glowing translucent fields. This one is light,
drawn, and matte — plaster and pigment, the vernacular of an architectural
section drawing, which is what a room analysis actually is. Three things pay for
it: (1) silence can be rendered as literal blankness, which a dark viewer cannot
do — on black, "no pressure" and "black background" are the same colour by
accident, here they are the same colour on purpose; (2) the page and the
visualisation can share one background, so the diverging scale's midpoint is the
paper itself and a node is honestly invisible rather than dimly grey; (3) it
makes the page recognisable at a glance in a genre that all looks alike.

---

## 3. Motion spec

Motion exists in exactly three places. Everything else — panels, tables,
sections — appears with no entrance animation, no scroll reveal, no parallax.

### 3.1 The lattice (the orchestrated moment)

One `requestAnimationFrame` loop drives the stage.

- **τ is not computed here.** Take it from the response:
  `modeDamping[i].tauS`, the value the core derived for *that* mode from the
  Eyring RT60 of the octave band containing its frequency (ADR 0017). Do not
  recompute it from `rtMid`, and do not use Sabine — the two are never blended.
  The page also shows `modeDamping[i].bandwidthHz` and, when
  `modeDamping[i].outOfBandRange` is true, says so (§5.6).
- **Pressure decays at half the energy rate.** The lattice draws *pressure*, so
  its envelope is `e^(−t/2τ)`, not `e^(−t/τ)`: energy falls by 1/e in τ, the
  pressure envelope in 2τ. ADR 0017 spells this out; getting it wrong makes every
  room look twice as dead as it is.
- **Slow time.** The mode really oscillates at 63.52 Hz, which is invisible. The
  page plays **one second of screen time = 2 cycles of the selected mode**, so
  the slowdown factor is `S = f_mode / 2`. The decay is slowed by *exactly the
  same factor*: `τ_display = τ · S`. The number of rings before silence is
  therefore physically exact — only the clock is stretched, and it is stretched
  identically for the untreated and treated rooms, so the comparison is honest.
- **Strike loop.** `t = 0` is a strike at full amplitude. The loop runs 8 s, then
  restarts after a 250 ms gap. For the 63.52 Hz mode, `S = 31.8`.
- **The payoff is real but it is bass-specific, and the page must be honest about
  that.** The 63.52 Hz mode borrows the 125 Hz band, where the bare room is
  2.48 s (τ = 179 ms → 2τ_display = 11.4 s: still ringing hard when the window
  ends). The PRD's "optimal" treatment — carpet, 4.33 m² of 50 mm wool, a
  curtain — takes the 125 Hz band only to ≈ 2.0 s (τ ≈ 145 ms), a change you can
  barely see, even though it takes RT_mid from 2.823 s to 0.448 s. Add real bass
  absorption (100 mm wool, a membrane trap) and the 125 Hz band falls to ≈ 0.2 s:
  τ ≈ 15 ms, 2τ_display ≈ 0.95 s, and the lattice is gone before the first
  second. **Eleven times faster, visible instantly — but only for treatment that
  absorbs at the frequency being drawn.** Do not fake the difference by driving
  the envelope from `rtMid`; that number describes 500 Hz–2 kHz, where this room
  has no enumerated modes at all. The material picker (§5.5) is what makes the
  right choice discoverable.
- **Per-point rendering.** For each lattice point with baked spatial amplitude
  `p = cos(nxπx/Lx)·cos(nyπy/Ly)·cos(nzπz/Lz)`:
  - `radius = R0 · |p| · env(t)` where `env(t) = e^(−t/(2·τ_display))`,
    `R0 = 0.055 m` in world space, minimum radius 0 (nodes vanish completely).
  - `signed = p · cos(2π·2·t) · env(t)`; `colour = ramp(signed)` where `ramp`
    maps −1 → `--ultramarine`, 0 → `--limewash`, +1 → `--bronze`, **clamped to
    [−1, 1] and never rescaled to the frame's own range.**
  - Each point keeps a 1px `--graphite-12` ring so the lattice's structure stays
    readable at the instant the field passes through zero.
- **Why size and colour are split.** Driving *size* with the oscillation makes
  the entire lattice blink out twice per cycle — a strobe, and a bad one. Size
  carries the standing pattern (spatially fixed, per ADR 0003), colour carries
  time. The shape persists; the hue breathes.
- 2 Hz colour cycling on small points against a light ground is below the 3 Hz
  photosensitivity threshold and is not a luminance flash. A **Pause** control is
  always present regardless of motion preference.

| Trigger | Motion | Duration | Easing |
|---|---|---|---|
| Mode selected | Cross-dissolve old amplitudes → new, then re-strike | 220 ms | `cubic-bezier(.2,.7,.3,1)` |
| Dimension changed | Camera re-frames to fit the new box | 400 ms | `cubic-bezier(.2,.7,.3,1)` |
| Material/coverage changed | No transition. The lattice's *shape* must not move — only the envelope decays faster from the next strike (ADR 0017) | — | — |
| Orbit drag | Damped inertia, factor 0.08 | — | — |
| Idle | Strike loop, 8 s + 250 ms gap | — | linear clock, exponential envelope |

### 3.2 The response curve

The SVG path is always sampled at **480 points across the log-frequency range**,
so successive paths are interpolable. On a new analysis the path morphs over
**320 ms, `cubic-bezier(.2,.7,.3,1)`**. Peaks visibly widen and slide together as
absorption rises; that is the second payoff and it is the only reason the morph
exists. Axis labels and the Schröder rule snap.

### 3.3 Numbers

**Numeric readouts never animate.** No count-ups, no rolling digits. A number in
flight is unreadable and implies a measurement that is not being taken. They
swap in a single frame.

### 3.4 Reduced motion

Under `prefers-reduced-motion: reduce`:

- the lattice renders **one static frame at t = 0** (peak compression, full
  amplitude) and the loop does not run;
- in its place, a small static **decay ruler** appears under the stage: a 200 ×
  44 px plot of `e^(−t/τ)` for the current room with the untreated curve ghosted
  behind it, labelled
  `Rings 2.48 s at 63.52 Hz — 158 cycles to silence · untreated 2.48 s`;
- a **Play once** button remains and runs a single 8 s strike when pressed —
  user-initiated motion is allowed, ambient motion is not;
- the curve morph, the camera re-frame and the cross-dissolve become instant;
- orbiting still works, because it is direct manipulation.

---

## 4. The 3D wave treatment

### 4.1 Chosen: a volumetric pressure lattice

**Sampling.** Step `s = clamp(cbrt(V / 12000), 0.10, 0.30)` m; per axis
`n = round(L/s) + 1` samples **inclusive of both walls** — rigid walls are
pressure antinodes (Neumann), so the boundary samples are the loudest points in
the room and dropping them would invert the story. For the reference room
(21.303 m³) this gives s ≈ 0.128 m and 24 × 22 × 21 ≈ 11,088 points.

**Rendering.** One `THREE.InstancedMesh` (or `gl.POINTS` with a custom shader).
The per-instance attributes are position and the baked scalar `p`. Per frame the
CPU updates **two uniforms only** — `uPhase = cos(2π·2·t)` and
`uEnv = e^(−t/τ_display)` — and the vertex/fragment shaders derive size and
colour. The buffer is rebuilt only when the room dimensions or the selected mode
change, never per frame.

**Room shell.** Graphite wireframe on the twelve box edges, 2px, full opacity.
Floor carries a 0.5 m grid at `--graphite-12`. Walls are not filled — the
lattice must be visible from every angle. Wall letters A/B/C/D are set in Plex
Mono along the floor edges so the naming used in the controls means something in
space. Apertures are drawn on their wall plane at their resolved rectangle: door
= `--graphite` 14% fill with a 1.5px outline; window = fine 45° cross-hatch with
a 1.5px outline. Openings are drawn in graphite, not in a pressure hue, because
they are material, not field.

**Camera.** Perspective, 38° FOV, orbit only (no pan, no roll). Polar clamped to
[10°, 88°] so you never end up under the floor; distance clamped to
[0.6·diagonal, 3·diagonal]. Default azimuth 38°, elevation 22°, framed with a
12% margin. Double-click or a **Reset view** button returns to the default.

**Fixed scale, permanently.** The legend under the stage reads
`−1 ▐▬▬▬▬▬▌ +1 · fixed scale — never rescaled to the field`. The shader receives
raw `p` in [−1, 1]; there is no max-finding pass anywhere in the render path.
Two different modes are therefore comparable by eye, which is the whole point of
ADR 0012.

### 4.2 Rejected alternatives

- **Nodal-plane isosurfaces** (translucent sheets at `p = 0`). Beautiful, and
  wrong for this brief: it draws only the places where nothing happens, hiding
  the antinodes — the loud spots the user is actually hunting. Worse, nodal
  planes are *stationary*: they do not move as the field oscillates and they do
  not shrink as it decays, so the page's payoff moment would have nothing to act
  on. Rejected on the decay alone. (The lattice gives the nodal planes for free
  anyway, as the empty sheets where the points vanish.)
- **Stacked translucent slices** (8–12 horizontal heatmapped planes). This is the
  rejected 2D heatmap multiplied by ten. At any oblique camera angle the slices
  occlude each other into mush, and at a flat angle it collapses back into the
  single 2D picture the client already turned down.
- **A single deformed membrane** (height-field over the floor plane). Reads as a
  landscape rather than as air, implies the field exists only at one height, and
  degenerates to a flat sheet for every mode with `nz` odd because `z = 0` is an
  antinode but the shape carries no z information at all.
- **Marching-cubes isosurfaces at |p| = 0.7.** Two closed blobs per antinode,
  expensive to recompute per amplitude, and the surfaces hide their own
  interiors. The lattice conveys the same volume with no mesh generation.

### 4.3 The client field must equal the server field

The stage evaluates `p` on the client (the API only serves 2D z-cuts, and a
volume would be dozens of requests). The formula is copied exactly from
`internal/modal/field.go` — **`cos`, not `sin`; endpoints inclusive**. In dev
builds, on first render, fetch
`/api/mode-field?lx=…&ly=…&lz=…&nx=…&ny=…&nz=…&plane=<Lz/2>&gridW=64&gridH=64`
and assert the maximum absolute difference against the client evaluation on the
same plane is `< 1e-12`; log once. If it ever fails, the client is wrong and the
server is right.

---

## 5. Component inventory

Copy is given verbatim. `{}` marks interpolated values.

### 5.1 Header — top of page, full width, 56px

- Left: `ROOM ACOUSTICS` (Plex Mono 500, uppercase, tracking).
- Right, status chip: default `catalog {v2} · c 343.0 m/s · updated {12:04}`;
  computing `Computing…` with a 2px `--bronze` underline that travels; failed
  `Couldn't compute — see below`.
- **No Analyse button.** Every control recomputes automatically, debounced
  350 ms, cancelling any in-flight request (`AbortController`). The current
  UI's explicit button is replaced because the page's whole argument is
  cause-and-effect: change a material, watch the room change.

### 5.2 The stage — left column, sticky, 100vh (capability 1, 2, 3, 4)

- The 3D room, lattice, apertures, wall letters, floor grid (§4).
- Legend: `−1 ▐ramp▌ +1` + `fixed scale — never rescaled to the field`.
- Mode readout, Plex Mono, all values straight from `modeDamping[i]`:
  `MODE {0 1 0} · {63.52} Hz · {axial}` /
  `Rings for {2.48} s · τ {179} ms · Δf {0.89} Hz`. When
  `outOfBandRange` is true, append ` †` linking to the footnote in §5.6.
- Controls: `⏸ Pause` / `▶ Play`, `↺ Strike again`, `Reset view`.
- **Loading**: the previous frame stays on screen at 35% opacity with the status
  chip showing `Computing…`. The stage never goes blank.
- **Error**: the room shell and last field remain; a plaster card over the lower
  third carries the error (§5.9).
- **Empty** (no mode selectable, e.g. `fMax` below the first mode): the room is
  drawn without a lattice and the readout says
  `No modes below {40} Hz. Raise the modal ceiling to see this room's first resonance at {57.17} Hz.`
- **No WebGL**: replace the canvas with a static SVG isometric of the room and
  the line `This browser can't draw the 3D room. Every number below is unaffected.`

### 5.3 Dimensions — right rail (capability 1)

Three number inputs, `step 0.01`, `min 0.1`, with a slider beneath each
(`0.5–12 m`) for coarse dragging. Labels: `Length Lx`, `Width Ly`,
`Height Lz`, unit chip `m`. Plus `Modal ceiling` (`step 10`, `min 20`, unit
`Hz`) with the hint `How high to enumerate modes. Above the Schröder frequency
they stop being separate events.`

- **Error** (`INVALID_DIMENSION`): inline under the field, oxide,
  `A room dimension must be greater than zero. Enter a length in metres.`

### 5.4 Openings — right rail (capability 4)

One block per aperture:

- Title `Door · {0.62} × {2.00} m` / `Window · {1.82} × {1.20} m`.
- `Wall` select: `A — spans the 3.00 m side`, `B — spans the 2.70 m side`,
  `C — spans the 3.00 m side`, `D — spans the 2.70 m side`. (Walls A and C span
  Lx; B and D span Ly. This is `geom`'s convention, not a guess.)
- `Width` / `Height` number inputs, `m`.
- `From the left` slider → `offsetM`, range `0 … wallWidth − widthM`, step 0.01,
  readout in m. `Sill height` slider → `sillM`, range `0 … Lz − heightM`.
  Both ranges are recomputed whenever the wall or a size changes, and the value
  is clamped into range at that moment, so an out-of-range position cannot be
  submitted. The origin edge is `x = 0` for walls A and C and `y = 0` for walls
  B and D — the label says "from the left" because the 3D view orients the wall
  that way when you click its letter.
- The rectangle actually drawn comes from the response's `placements` array, not
  from the local slider values, so the picture is always the geometry the core
  resolved. Until the first response arrives, draw from the local values.
- `Remove` (text button). Footer actions: `+ Add a door`, `+ Add a window`.
  A new door defaults to 0.82 × 2.03 m on the first wall with room for it; a new
  window to 1.20 × 1.20 m, centred, sill (Lz − h)/2.
- Standing note, `--graphite-72`, 14px:
  `Position is drawn, not modelled: absorption depends on an opening's area, not on where it sits.`
  This is the truthful statement of `geom.Aperture`'s contract, and it stops the
  UI from implying an effect the core does not compute.
- **Empty**: `No openings. A bare room is a legitimate room — add a door or a window if yours has one.`
- **Errors**: `APERTURE_EXCEEDS_WALL` →
  `The openings on Wall {A} add up to {8.4} m², more than the wall's {7.89} m². Make one smaller or move it to another wall.`
  Fit failures (`ApertureFitError` with `Dimension` = `offsetM` or `sillM`) →
  `This {window} runs {0.31} m past the edge of Wall {B}. Slide it back or make it narrower.`
  `APERTURE_OVERLAP` → `The door and the window overlap on Wall {A}. Two openings can't occupy the same part of a wall.`
  Note that two apertures on one wall with no explicit position both centre and
  therefore collide; the UI always sends explicit positions, so this should only
  ever be reachable by the user genuinely dragging one over the other.

### 5.5 Surfaces and materials — right rail (capabilities 5, 6)

One row per surface, always in canonical order: Floor, Ceiling, Wall A, Wall B,
Wall C, Wall D, Door, Window. Door and Window rows exist only when that aperture
exists.

Each row:

```
FLOOR                                  Lx·Ly        8.10 m²
[ Thin carpet                       ▾ ]
Coverage  ▬▬▬▬▬▬▬▬●  100%              8.10 m² treated
```

- **Area is a readout, never an input.** Next to it, a mono formula chip stating
  where it came from: `Lx·Ly` (floor, ceiling), `Lx·Lz` (walls A, C),
  `Ly·Lz` (walls B, D), `w·h` (door, window). When a wall carries openings the
  chip shows the subtraction: `Ly·Lz − 2.18`, and the value shown is the net
  area. This is the single most important fix to the current UI: the user cannot
  type an area, therefore cannot type an impossible one.
- **Material select**: first option `Keep the default ({Painted concrete/plaster})`
  (value `""`), then all 46 catalog materials, each labelled
  `{Mineral wool panel 50 mm} · α₁₂₅ {0.20}` — **the 125 Hz coefficient, shown in
  the label, not hidden in a tooltip.** That band is the one governing everything
  the lattice and the mode list show, and it is the difference between a material
  that changes the picture and one that only changes RT_mid. `α₁₂₅ 1.00` for
  100 mm wool next to `α₁₂₅ 0.02` for thin carpet teaches more about bass
  treatment than a paragraph would. The full six-band curve goes in the option's
  `title`. Selecting the default option pins coverage to 100% and disables the
  slider.
- **Coverage slider**: 0–100%, step 1, snapping to 0/25/50/75/100 (hold Shift for
  step 1). `aria-valuetext="{5.02} square metres of {8.10}"`. Readout to the
  right in m², computed as `fraction × derivedArea`.
  - At 100%: send `{surface, materialId}` with **no** `areaM2` — a blank area
    means the whole surface (ADR 0009).
  - Between: send `areaM2 = min(round(fraction × area, 4), area)`. The clamp is
    what keeps float noise from ever producing `SURFACE_OVERFLOW`.
  - At 0%: send **nothing at all** for that surface, and show
    `Untreated — stays {painted concrete/plaster}.`
- **Remainder line** whenever coverage is between 0 and 100:
  `{5.60} m² stays {painted concrete/plaster}.` This makes the partial-area rule
  visible instead of buried.
- **Loading** (catalog not yet fetched): rows render with the area readouts live
  and the select disabled showing `Loading materials…`.
- **Empty / catalog failure**:
  `The material catalog didn't load, so surfaces can't be treated yet.` +
  `[ Try again ]`. Dimensions, modes and the lattice still work — geometry does
  not depend on the catalog.
- **Error** `UNKNOWN_MATERIAL`:
  `{mineralwool_panel_50} isn't in catalog {v2}. Pick another material.`

### 5.6 Modal zone — full width (capabilities 8, 10)

Eyebrow `MODAL MODEL · valid below {728} Hz`, H2 `WHAT RESONATES`.

**Census line**: `{92} modes below {300} Hz — {13} axial, {42} tangential, {37} oblique.`
(Those are the reference room's real counts. The list is long by design: axial
modes are the trouble, and the tick device below is what makes them findable in
92 rows.)

**Mode list** — six columns, `n` (`0 1 0`), `Hz`, `type`, `weight`, `Δf`
(`modeDamping[i].bandwidthHz`), `ring` (`modeDamping[i].tauS` in ms); internal
scroll, sticky header, each row a `<button>` in a `<tr>` so it is keyboard
reachable; ↑/↓ move selection. On mobile the last two columns drop out and
appear in the selected-mode readout instead.

- Mode type is encoded structurally, not by tint: a left tick 3px for axial,
  1px for tangential, none for oblique — thickness tracks the energy weights the
  core assigns (1.0 / 0.5 / 0.25). The `type` and `weight` columns still say it
  in words and numbers.
- Selected row: `--graphite` fill, `--plaster` text.
- **Overlaps** (the 63.52 / 65.21 idea, preserved and upgraded): the two rows are
  joined by a bracket in the left gutter with the label
  `Δ {2.7}% → one peak`. Under the list:
  `Modes within 5% of each other don't arrive as two events. They sum into one peak — this room's loudest problem.`
  Selecting either row of a bracketed pair also draws the second mode's nodal
  outline as a dashed graphite silhouette in the stage, because the two are heard
  together.
- **Borrowed band** (`modeDamping[i].outOfBandRange === true`): the `Δf` and
  `ring` cells carry a `†` and the footnote reads
  `† Below 88 Hz the catalog has no absorption data, so these modes borrow the
  125 Hz band's decay ({2.48} s). For a room this size that is most of the modal
  range, not an edge case.` This is the reference room's normal state — 57.17,
  63.52 and 65.21 Hz are all below the 125 Hz band's lower edge — so the footnote
  must be designed as a permanent fixture, not as a rare warning.
- **Empty**: `No modes below {300} Hz. This room's first resonance is at {57.17} Hz — raise the modal ceiling.`

**Response curve** — SVG, 100% × 260px (200px mobile) (capability 9):

- x: log scale, 20 Hz → `fMax`. Ticks 20, 30, 50, 63, 100, 125, 200, 250, 300.
- y: relative level in dB, −24 … +12, gridlines every 6 dB.
- `L(f) = 10·log10( Σᵢ wᵢ · (Δfᵢ/2)² / ((f − fᵢ)² + (Δfᵢ/2)²) ) − ref`, where
  `wᵢ` is `modes[i].energyWeight` and **`Δfᵢ` is `modeDamping[i].bandwidthHz`,
  taken from the response, not computed**. The core already derives it as
  `2.2/RT60` from the Eyring value of the octave band containing the mode
  (ADR 0017); recomputing it client-side from Sabine would silently blend the two
  methods. `modeDamping[i].freqHz` echoes the mode frequency — assert it matches
  `modes[i].freqHz` rather than trusting the array order.
  Real numbers for this room: untreated, the 125 Hz Eyring value is 2.48 s, so
  Δf ≈ **0.89 Hz** and the 63.52 / 65.21 pair (1.69 Hz apart) draws as two razor
  peaks touching at the base. The PRD's "optimal" treatment barely absorbs bass —
  its 125 Hz band is still ≈ 2.0 s, so Δf only reaches ≈ 1.1 Hz. Put 100 mm
  mineral wool and a membrane trap in and the 125 Hz band drops to ≈ 0.22 s,
  Δf ≈ **10 Hz**, and the pair fuses into one broad hump.
  **That difference is the lesson, not a defect.** Treatment that only kills the
  top end moves RT_mid a long way and moves the modal peaks almost not at all;
  only bass absorption widens them. The ghost curve is what makes that visible,
  and the page must not imply otherwise.
- **Peak frequencies never move.** Absorption changes `bandwidthHz` and `tauS`
  and nothing else — the eigenfrequencies come from the dimensions and `c` alone.
  A curve that slides its peaks sideways when a material changes is showing
  something that does not happen (ADR 0017). Only the widths animate.
- `ref` is computed **once, from the untreated curve**, and reused for the
  treated curve. Recomputing it per analysis would re-zero the axis and hide the
  very change the chart exists to show.
- The untreated curve is always drawn behind the current one as a 1px
  `--graphite-24` ghost, labelled `Untreated, for comparison.` It comes from
  `POST /api/compare` with two scenarios (untreated + current) in one request.
- The five tallest peaks carry a mono label at the apex; a merged pair is
  labelled once, as `63.5 + 65.2`.
- **Schröder rule**: a 2px vertical `--graphite` rule at `f_s` with the label
  `f_s {290} Hz` when `f_s ≤ fMax`. When it is above the ceiling — which is the
  untreated reference room's case, `f_s = 728 Hz` — the rule is replaced by a
  flag pinned to the right edge:
  `f_s = {728} Hz, above this chart — every peak here is in the modal regime.`
- **Loading**: the previous path holds at 40% opacity.
- **Empty**: axes only, plus `No modes to plot below {300} Hz.`

### 5.7 The Schröder band — full width, between the two zones (capability 10)

A 3px `--graphite` rule spanning the page, broken by the value set in
`--t-num-xl`:

```
═════════════════ f_s = 728 Hz ═════════════ 290 Hz treated ═════════════════
```

Beneath, 19px Archivo, max 60ch:
`Below this line the room is a handful of separate resonances you hear one at a
time. Above it, it is a single decay time. The two are different physical
models and this page never blends them.`

When treatment moves the boundary, the second value appears with the label
`treated` and the untreated value stays visible — watching `f_s` fall from
728 Hz to 290 Hz is how the user learns that treatment shrinks the modal regime
itself. If no treatment is applied, only one value is shown.

### 5.8 Statistical zone — full width (capability 7)

Eyebrow `STATISTICAL MODEL · valid above {728} Hz`, H2 `HOW LONG IT RINGS`.

- Two `--t-num-xl` readouts side by side: `{2.823} s` / `Sabine RT_mid` and
  `{2.785} s` / `Eyring RT_mid`. Beside them, mono: `V {21.303} m³`,
  `S {46.182} m²`.
- Band table, two rows × six bands (transposed on mobile). Behind each number, a
  `--graphite-12` bar scaled to the largest RT60 in the table — **one fixed scale
  for both methods**, stated in the caption, so Sabine and Eyring stay
  comparable.
- Method note: `Sabine and Eyring answer the same question from different
  assumptions. Eyring is the better estimate when a room is well absorbed;
  Sabine is the figure most published data uses. They are computed separately and
  never averaged.`
- Proportion line: `Ratios {1.000 : 1.027 : 1.141} — {OUTSIDE the Bolt envelope:
  the dimensions are too close to each other, so modes pile up}. {Modal count
  DECREASES somewhere as frequency rises (Bonello violated) — a gap in the low-end
  response}.` Both branches of both sentences come from the current UI verbatim;
  the reference room fails both checks. Bolt is a screen, not a certificate
  (ADR 0011), and the existing wording already says so — keep it.
- **Loading**: numerals become `—.———` in mono, same width (tabular figures make
  this jump-free).
- **Error** `NO_ABSORPTION`: `Every surface in this room absorbs nothing at
  {125} Hz, so there is no decay time to compute. Give at least one surface a
  material.`

### 5.9 Error surface — inline, adjacent to its cause

Errors are rendered where they were caused (field-level under the field,
section-level at the top of the section), never as a page-wide banner:

```
▌ Can't compute this room
▌ {The openings on Wall A total 8.4000 m2, which exceeds the wall's 7.8900 m2}
▌ [ Try again ]
```

3px `--oxide` left rule on `--plaster`, heading Archivo 600, body = **the API's
own message**, which already names the offending surface, material or dimension.
An unrecognised `code` falls back to the API message alone with the heading
`Can't compute this room`. Never "Oops", never "Something went wrong", never an
apology.

### 5.10 Footer

`Catalog {v2} · c = {343.0} m/s · Sabine and Eyring computed separately, never
blended · {92} modes enumerated to {300} Hz.`

---

## 6. Self-critique

I reviewed this plan against the brief after drafting. Five things were generic
or wrong, and here is what changed.

1. **The palette started as an AI default and I nearly shipped it.** Draft one
   was a dark slate-indigo ground with amber and cyan pressure poles — which is
   default (2), "near-black plus an acid accent", with a second accent bolted on
   to pretend otherwise. What killed it was arithmetic, not taste: I wanted the
   page background to *be* the zero of the diverging scale, and on a mid- or
   dark-luminance ground a diverging pair cannot reach 3:1 in both directions
   (any mid-luminance chromatic pole lands within 2:1 of a mid ground). Forcing
   the ground to a light limewash makes both poles necessarily dark — bronze
   `#A8630A` at 3.4:1 and ultramarine `#4F4CD6` at 4.6:1 — which is how I ended
   up with a light 3D viewer, the one genuinely unusual thing here. The
   constraint produced the idea.

2. **I had numbered the two halves "Movement I / Movement II".** That is exactly
   the decorative numbering the brief warns about: the numerals encoded nothing
   the headings did not already say. Replaced with the model-in-force eyebrow
   (`MODAL MODEL · valid below 728 Hz`), which carries a live value, changes when
   the user treats the room, and teaches ADR 0002's two-regime split as a side
   effect of being read.

3. **The lattice's first version strobed.** I had size oscillating with
   `cos(2πft)`, which is literally correct and visually intolerable — the entire
   field blinks out twice per cycle. Split the encoding: size carries the
   standing pattern (spatially fixed), colour carries the oscillation. The shape
   persists, the hue breathes, and the nodal planes stay legible as permanent
   voids instead of flickering.

4. **IBM Plex Mono is a default pick and I kept it deliberately.** Naming it is
   part of the critique: I tested Fragment Mono (no bold — dead on arrival in a
   table header), DM Mono (tops out at medium) and Martian Mono (too wide for a
   seven-column band table at 15px). Plex Mono has tabular figures, a slashed
   zero and three usable weights. Personality is spent on Big Shoulders; the data
   face is spent on being right at 15px. A quirky mono here would have been
   decoration paid for with legibility, in the one place this page cannot afford
   it.

5. **I designed a scroll-docking hero canvas and cut it.** The canvas was going
   to start full-bleed and animate into the left column on first scroll. It is a
   trick, it janks on resize, and a sticky column achieves the identical result —
   the room stays visible while you edit it — with no scroll listener. The brief
   asks for one orchestrated moment; that moment is the decay, and spending
   motion budget on a scroll effect would have diluted it.

6. **My payoff moment was very nearly a lie, and checking the arithmetic caught
   it.** I had written the decay envelope as `τ = RT_mid/(6·ln10)` — 204 ms
   untreated, 32 ms treated, a six-fold change the brief itself quotes. Then I
   computed what the PRD's "optimal" treatment actually does at 125 Hz, the band
   the drawn 63.52 Hz mode borrows: 2.51 s → ≈ 2.07 s. Almost nothing. RT_mid is
   the mean of the 500 Hz, 1 kHz and 2 kHz bands, and **this room has no
   enumerated modes anywhere near them.** Driving the lattice from RT_mid would
   have produced a spectacular, convincing, wrong animation — carpet a room and
   watch its bass mode die. Fixed by taking τ and Δf per mode from
   `modeDamping[]` (ADR 0017), and by turning the finding into design: the
   material picker now shows α₁₂₅ in every option label, so the user can find the
   materials that actually move the picture. The payoff is still spectacular —
   real bass treatment takes τ from 179 ms to ≈ 15 ms — it is just now earned.

One thing I am deliberately leaving as a known tension: the 8-second strike loop
never lets the untreated room finish decaying. That is honest (it *doesn't*
finish; the 63.52 Hz mode rings for 2.48 s, which is 158 cycles, and no watchable
clock shows all of them) but a user could read the loop restart as the animation
glitching. The mitigation is the `Rings 2.48 s · τ 179 ms` readout plus the
visible 250 ms gap before the re-strike. If user testing shows the restart reads
as a bug, add a 400 ms fade-to-nothing before the gap — do **not** speed up the
decay to make it fit.

---

## 7. Implementation notes

**These are the things that will silently ruin the page if they are got wrong.**

1. **ADR 0003 currently forbids this design.** It states: *"The render is a
   static 2D heatmap. There is no time axis and no animation."* Its *physics*
   decision stands and this plan obeys it — the visualisation is the standing-wave
   field of one eigenmode, `cos` not `sin`, antinodes at the walls. Its *render*
   decision does not. Before this lands, write **ADR 0018 — the standing wave is
   rendered in three dimensions and animated** (0017 is taken: aperture position
   and modal damping), superseding 0003's render consequence only, and update
   PRD §B8, which still reads "2D heatmap … no visual polish". Do not silently
   contradict an accepted ADR.

   ADR 0017 was written for this frontend and already supplies what the animation
   needs: `placements` (the resolved aperture rectangles) and `modeDamping`
   (per-mode `tauS`, `bandwidthHz`, `rt60S`, `band`, `outOfBandRange`), plus the
   `APERTURE_OVERLAP` code. Read it before writing any of §3, §4 or §5.6.

1b. **Absorption changes decay and width, never frequency or shape.** ADR 0017's
   central sentence, and the single easiest way to make this page a lie: the
   lattice pattern and the peak positions are functions of `Lx, Ly, Lz, c` alone.
   When a material changes, exactly two things may move on screen — how fast the
   lattice fades and how wide the curve's peaks are. If anything else moves, the
   implementation is wrong, and it will look more convincing than the correct
   version.

2. **The pressure scale is fixed at [−1, +1] and is never normalised** — not per
   frame, not per mode, not per field (ADR 0012). There must be no
   min/max-finding pass anywhere in the render path. A field that is flat zero
   because the cut lands on a node must render as flat nothing, and the page says
   so rather than inventing contrast. The same rule extends to the response
   curve: its dB reference is computed once from the untreated curve and reused
   for the treated one.

3. **Copy the field formula from `internal/modal/field.go` character for
   character**: `p = cos(nx·π·x/Lx)·cos(ny·π·y/Ly)·cos(nz·π·z/Lz)`, endpoints
   inclusive. `sin` would put nodes at the walls and invert the entire picture.
   Keep the dev-time assertion against `/api/mode-field` described in §4.3.

4. **Surface area formulas follow `geom`, not intuition.** Walls A and C span Lx
   (`Lx·Lz`); walls B and D span Ly (`Ly·Lz`). Floor and ceiling are `Lx·Ly`.
   Subtract only the apertures actually placed on that specific wall. Never let
   the user type an area.

5. **Coverage → `areaM2` mapping**: omit the field entirely at 100% (blank means
   the whole surface, ADR 0009); omit the whole assignment at 0%; otherwise send
   `min(round(fraction × derivedArea, 4), derivedArea)`. The clamp exists so
   float noise cannot trip `SURFACE_OVERFLOW`. The core tolerates 1e-9; do not
   rely on it.

6. **Aperture position is presentational.** `geom.Aperture.OffsetM` / `SillM`
   affect the drawing and nothing else — absorption enters through area alone,
   and ADR 0017 asserts it with a byte-for-byte response comparison. Always send
   **explicit** `offsetM` and `sillM`, and **draw from the response's
   `placements` array**, never from the client's own copy of the default rule.
   The UI must never imply position changes RT60; the standing note in §5.4 is
   not optional.

7. **The Schröder frequency is routinely above the modal ceiling.** Untreated,
   this room's `f_s` is 728 Hz against a 300 Hz ceiling. The curve must handle
   the off-chart case with the edge flag, not clip the rule to the axis and imply
   a boundary that is not there.

8. **Two requests per analysis, in parallel**: `POST /api/analyze` (current plan
   → modes, RT60, Schröder, proportion, breakdown) and `POST /api/compare`
   (untreated + current → the ghost curve and the "was 728 Hz untreated" value).
   Debounce 350 ms, and abort the in-flight pair on every new edit
   (`AbortController`) — a stale response overwriting a fresh one is the classic
   failure here.

9. **No build step, and it must work offline.** Three.js **r185.1 is already
   vendored** at `web/vendor/three/` — `three.module.min.js` (which imports
   `./three.core.min.js`, so both must stay side by side) and
   `addons/controls/OrbitControls.js`, which resolves the bare specifier `three`
   through an import map that `index.html` must declare. Read
   `web/vendor/three/README.md` before touching any of it. Fonts go in
   `web/fonts/`. No npm, no bundler, no CDN, and nothing that assumes a network.
   The rest of the app is plain ES modules.

10. **Lattice performance**: cap at 12,000 points; rebuild the instance buffer
    only on room-dimension or mode change; per frame update two uniforms and
    nothing else. Stop the rAF loop when the stage is off-screen
    (`IntersectionObserver`) and when the tab is hidden.

11. **Accessibility floor**, all non-negotiable:
    - Focus is visible everywhere: `outline: 2px solid var(--focus); outline-offset: 2px`
      plus a 2px `--focus-halo` ring so it reads on both limewash and plaster.
      `outline: none` appears nowhere in the stylesheet.
    - Every slider is a real `<input type="range">` with an `aria-valuetext` in
      the user's units (`"5.02 square metres of 8.10"`, `"1.19 metres from the
      left edge"`).
    - The canvas carries `role="img"` and a live `aria-label`:
      `"Room 3.00 by 2.70 by 2.63 metres. Mode 0 1 0 at 63.52 hertz, axial.
      Pressure decaying with a reverberation time of 2.82 seconds."` Everything
      the canvas shows is also in the mode table — the canvas is never the only
      channel.
    - Colour is never the only channel (type by tick thickness *and* a text
      column; overlap by bracket *and* label; pressure sign by hue *and* the
      legend text).
    - Touch targets ≥ 44px on mobile; the coverage slider gets a 48px hit area.
    - `prefers-reduced-motion` as specified in §3.4;
      `prefers-contrast: more` lifts `--graphite-12` rules to `--graphite-24`
      and the floor grid to 24%.
    - The page is usable at 200% zoom and reflows to one column without
      horizontal scrolling.

12. **What not to add.** No dark mode. No scroll-triggered reveals. No animated
    numbers. No auto-normalised colour. No "AI insights" panel. No source
    position, no listener position, no ray tracing — none of it is in the core,
    and drawing it would be illustration, which this page does not do.

---

## 8. Reference figures for the implementer

The reference room (3.00 × 2.70 × 2.63 m, wooden door 0.62 × 2.00 on Wall A,
single-glazed window 1.82 × 1.20 on Wall B). Every value below was recomputed
against the catalog and the goldens while writing this plan; if the built page
disagrees with these, the page is wrong.

| Quantity | Untreated | PRD §B2 optimal |
|---|---|---|
| V, S | 21.303 m³, 46.182 m² | same |
| Sabine per band (125…4k) | 2.51 · 3.13 · 2.55 · 2.82 · 3.10 · 2.33 | 125 Hz ≈ 2.07 |
| Eyring per band (125…4k) | 2.48 · 3.09 · 2.51 · 2.79 · 3.06 · 2.30 | 125 Hz ≈ 2.0 |
| RT_mid (mean of 500/1k/2k) | **2.823 s** Sabine, 2.785 s Eyring | **0.448 s** Sabine |
| Schröder f_s = 2000·√(RT_mid/V) | **728.0 Hz** (above the 300 Hz ceiling) | **290 Hz** |
| Modes below 300 Hz | **92** — 13 axial, 42 tangential, 37 oblique | same (geometry only) |
| First six modes | 57.17 (1,0,0) · 63.52 (0,1,0) · 65.21 (0,0,1) · 85.46 (1,1,0) · 86.72 (1,0,1) · 91.03 (0,1,1) | same |
| Worst overlap | 63.52 / 65.21 Hz, Δ 2.7%, 1.69 Hz apart | same |
| Bolt / Bonello | both fail | both fail |

Per-mode damping for the 63.52 Hz mode, the one the hero draws — these are the
numbers the animation is driven by, and they come from `modeDamping[]`, derived
from **Eyring**, band-clamped, `outOfBandRange: true`:

| | Untreated | PRD §B2 optimal | With real bass absorption |
|---|---|---|---|
| `band` / `rt60S` | 125 Hz / 2.48 s | 125 Hz / ≈ 2.0 s | 125 Hz / ≈ 0.2 s |
| `tauS` | 179 ms | ≈ 145 ms | ≈ 15 ms |
| `bandwidthHz` | 0.89 Hz | ≈ 1.1 Hz | ≈ 10 Hz |
| the 63.52/65.21 pair | two razor peaks | still two peaks | one fused hump |

The middle column is the trap: RT_mid falls by a factor of six while the thing
on screen barely changes. That is not a bug in the model, it is what that
treatment does, and the page's job is to show it rather than hide it.

Surface areas, all derived and none typed: floor 8.100, ceiling 8.100,
Wall A 7.890 − 1.240 = 6.650, Wall B 7.101 − 2.184 = 4.917, Wall C 7.890,
Wall D 7.101, door 1.240, window 2.184 — total 46.182 m². An aperture relocates
area out of its wall; it never adds any.
