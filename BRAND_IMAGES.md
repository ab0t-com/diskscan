# diskscan — Brand & Imagery Brief

This document is the visual contract for everything we make to represent
`diskscan` publicly: GitHub repo card, landing page, social, docs headers,
talk slides. It contains a short brand bible and **fifteen** fully written
image briefs. Each brief is written as if speaking to a thoughtful human
illustrator, photographer, or 3D artist — the kind you'd hand a paragraph
to and trust them with the result. The briefs are designed to be pasted
directly into a frontier image model (Imagen 4, Midjourney v6, SDXL with
a craftsman model) and produce on-brand output without iteration.

A separate reshape/crop checker enforces aspect ratios; each brief lists
the canonical pixel dimensions it should ultimately land at.

---

## 1. What `diskscan` is, in one paragraph

`diskscan` is a single-file Go program that walks a filesystem and emits
a structured JSON report intended to be **read by an AI agent**. It finds
the biggest consumers of disk, flags forgotten data, classifies waste by
category (caches, build artefacts, logs, docker state, backups), and
explicitly states what it could *not* see (permission-denied dirs,
unscanned mounts). It is read-only, security-aware, and ships with a
typed playbook so an agent can take the report and propose a cleanup
plan. The whole project is a small, sharp tool — the kind you'd find in
a field surveyor's kit, not in an enterprise console.

## 2. Who it is for

Operators, SREs, platform engineers, and the AI agents that act on their
behalf. People who run small to mid-sized fleets, who have felt the
panic of a 92% full disk, and who appreciate things that explain
themselves. Not enterprise procurement. Not consumer. The energy of a
well-stocked workshop, not a SaaS dashboard.

## 3. Brand direction: **Field Survey**

The product is a survey tool. So the brand is the world of *surveying*
broadly construed — topographic mapping, geological cross-sections,
archaeology, archive cataloguing, forensic examination. Calm, methodical,
expert. Patina without preciousness. The vibe of an old ordnance survey
chart that has been carefully unfolded on a workbench under a single
warm lamp.

What this rules **out**: corporate gradient blues, AI-purple, glassmorphic
SaaS landing pages, "futuristic HUD" sci-fi, anything aggressive or alarm-
clock red. The disk crisis is the user's problem; we are the **steady
hand** that helps. We do not amplify panic.

### Palette

| Role | Name | Hex | Notes |
|---|---|---|---|
| Page / background | Parchment cream | `#F2EAD7` | warm, light, technical-paper |
| Alternate background | Drafting white | `#FAF7EE` | for cleaner compositions |
| Primary ink | Deep ink | `#1A1815` | charcoal, never pure black |
| Structural cool | Slate | `#445566` | shadows, secondary linework |
| Survey accent | Survey orange | `#D4633A` | the "found it" mark; flags, highlights |
| Precision detail | Brass | `#B8893A` | gold-leaf for value marks, sparingly |
| Negative-space | Pale linen | `#E8DEC4` | recessive areas, deeper paper notes |

Use **one** dominant ink colour per image plus survey-orange as the
single warm accent. Never split warm/cool accents within the same image —
discipline is the point.

### Texture & feel

A hint of paper grain, a hint of cotton-fiber edge. Pen-and-ink linework
should look drawn with a real nib — varied weight, occasional bleed.
Where photography is used, it should feel like editorial photography
from a magazine like *Field Notes* or *MONOCLE*: natural light, real
surfaces, no glossy stock-photo sheen.

### Type direction (when type appears in an image)

- **Headlines / labels in image**: editorial serif. Reference: Lyon Text,
  Tiempos, Source Serif. Light tracking. Never a "techy" geometric sans.
- **Data callouts in image**: a humanist monospace. Reference: Berkeley
  Mono, JetBrains Mono, IBM Plex Mono. Always rendered as if printed,
  not pixel-stamped.

### What every image must do

1. **Convey one idea.** If you can't summarise the image in five words,
   the brief is too busy.
2. **Feel measured.** Slow shutter speed. Considered composition.
3. **Reward a second look.** A small detail rewards the viewer who
   leans in — a flag marker, a labelled cross-section, a margin note.
4. **Sit beside the others.** All fifteen images should feel like
   plates in the same atlas.

---

## 4. Aspect ratios in use

The image-checker reshapes to whichever of these the brief specifies.
Never change aspect mid-image; always pad with parchment cream `#F2EAD7`
on the smallest dimension if a model produces a slightly off-ratio file.

| Aspect | Pixels (target) | Use |
|---|---|---|
| 16:9 | 1920×1080 | landing-page hero, slide decks |
| 2:1  | 1280×640  | GitHub social preview |
| 1.91:1 | 1200×630 | Open Graph / Twitter card |
| 3:2 | 1500×1000 | editorial / feature images |
| 1:1 | 1024×1024 | icon, square tile, motif |
| 4:5 | 1080×1350 | tall portrait, vertical social |

---

# The 15 image briefs

Each brief follows the same structure so an artist (or model) can scan
quickly:

- **Purpose** — where the image lives
- **Aspect / dimensions** — what the checker will enforce
- **One-line idea** — the elevator
- **The layered composition** — what's in the background, midground,
  foreground; how the eye should travel
- **Lighting** — direction, quality, temperature
- **Palette emphasis** — which of the brand colours dominate
- **The feeling** — what an empathetic viewer should feel in five seconds
- **Anti-patterns** — what would make this brief fail
- **The full prompt** — a paragraph that captures all of the above,
  ready to paste to an image model

---

## Image 01 — The Atlas Hero

**Purpose**: full-bleed hero on the landing page; the first thing a
visitor sees. Sets the tone for everything else.

**Aspect / dimensions**: 16:9 — 1920×1080.

**One-line idea**: an unfolded topographic chart of an unfamiliar
territory, lit by a single workshop lamp.

**Layered composition**

- *Background layer*: a vast wooden workshop table photographed nearly
  flat-on, warm parchment colour. Faint grain. The edges of the table
  fall off into shadow on the left and right; the chart is the subject.
- *Midground layer*: a large, slightly crumpled topographic chart
  unfolded across the table. The chart itself is the bulk of the image
  — contour lines in deep ink, watercourses in faint slate, hatch
  shading. Labelled regions in editorial serif with small numbers in
  monospace. The terrain mapped is **abstract** — clearly a survey of
  *something*, but not a real place; the eye should read "this is a
  survey of disk usage", not "this is Yosemite". Subtle category
  callouts in the margins: *cache_npm*, *backups*, *journal*, *docker
  state*. Tiny survey-orange flag markers planted on three of the
  largest features.
- *Foreground layer*: at lower right, a small brass-handled magnifying
  glass partially overlapping the chart, casting a long warm shadow.
  At lower left, a folded edge of the chart with a small handwritten
  margin note in serif italic: *"81% full — see plate 3."*

**Lighting**: a single warm tungsten lamp from upper right, raking
across the paper to catch the grain. Soft shadows. Slight vignetting.

**Palette emphasis**: parchment cream and deep ink dominate; survey
orange appears only in the three flag markers; a touch of brass on the
magnifier handle.

**The feeling**: arriving at a workbench where someone competent has
laid out the problem for you. Quiet authority. You can put your coffee
down and breathe.

**Anti-patterns**: digital screen glow; HUD overlays; futuristic
holograms; pure-white background; cartoon style; perspective tricks.

**The full prompt** (paste verbatim):

> Editorial top-down photograph, late evening, of a worn wooden
> workbench. Across the bench is unfolded a large topographic survey
> chart of an imaginary, dignified terrain rendered in fine pen and ink
> on warm parchment cream paper (hex `#F2EAD7`). The chart fills most of
> the frame and uses deep charcoal ink (`#1A1815`) for contour lines and
> labels, slate blue (`#445566`) for watercourses and shadows. Three
> small survey-orange (`#D4633A`) triangular flag markers are pinned to
> the three largest features. Tiny monospace callouts in the chart
> margins read *cache_npm*, *backups*, *journal*, *docker state*. A
> brass-handled magnifying glass rests at lower right casting a long
> warm shadow; at lower left a folded corner of the chart shows a
> handwritten margin note in a careful italic serif: *"81% full — see
> plate 3."* Light comes from a single warm tungsten lamp at upper
> right, raking across the paper grain. Composition calm and
> deliberate. Atmosphere of an ordnance survey office at the end of a
> long day. No digital screens, no glow, no HUDs. 1920×1080.

---

## Image 02 — The Repo Card

**Purpose**: GitHub social preview — the thumbnail shown when the repo
URL is shared in Slack, X, Discord. Must read at small sizes.

**Aspect / dimensions**: 2:1 — 1280×640.

**One-line idea**: the wordmark `diskscan` centred over a single
diagonal cross-section of a stratified disk.

**Layered composition**

- *Background layer*: full parchment cream (`#F2EAD7`), unbroken. Subtle
  paper grain.
- *Midground layer*: across the lower two thirds, a single horizontal
  geological cross-section about 120px tall, drawn in ink. The strata
  represent disk usage categories — labelled in small monospace under
  each band: *operating system*, *applications*, *user data*, *cache*,
  *logs*, *junk*. The *cache* and *logs* bands are visibly thicker;
  the *junk* band has a small survey-orange flag planted in it.
- *Foreground layer*: centred above the cross-section, the wordmark
  **`diskscan`** in a generous editorial serif, low-contrast deep ink.
  Beneath it in monospace, smaller: *a field survey for your disk*.

**Lighting**: even, flat, like a museum plate. No drama; legibility
wins at 200px.

**Palette emphasis**: parchment + deep ink; one survey-orange flag.

**The feeling**: this is a serious tool, made by people who care about
craft. Curiosity to click through.

**Anti-patterns**: large logos, gradients, drop shadows, glossy
backgrounds, three-quarter perspective, dark mode versions.

**The full prompt**:

> Flat editorial graphic on warm parchment cream paper (`#F2EAD7`). In
> the lower two thirds, a single horizontal geological cross-section
> drawn in fine deep-charcoal ink (`#1A1815`), about 120 pixels tall,
> showing six labelled strata stacked top to bottom: *operating
> system*, *applications*, *user data*, *cache*, *logs*, *junk*. Labels
> rendered in clean humanist monospace beneath each band. The *cache*
> and *logs* bands are noticeably thicker than the others. In the
> *junk* band, a single small survey-orange (`#D4633A`) triangular
> flag is planted, casting a faint pencil shadow. Above the
> cross-section, centred, the wordmark **diskscan** in a generous
> low-contrast editorial serif. Below the wordmark, in smaller
> monospace italic: *a field survey for your disk*. Even flat museum-
> plate lighting. No 3D, no gradients, no glow. 1280×640.

---

## Image 03 — The Open Graph Card

**Purpose**: social link preview for tweets, Slack pastes, link-share
embeds. Optimised for 1.91:1 OG specification.

**Aspect / dimensions**: 1.91:1 — 1200×630.

**One-line idea**: a hand placing a small surveyor's pin into a chart,
caught mid-motion.

**Layered composition**

- *Background layer*: half-folded topographic chart at a slight angle,
  filling the frame, lit warmly.
- *Midground layer*: in the centre, a single hand (rendered as
  illustration, not photo — pen-and-ink linework, palm side down,
  three-quarter view, period-neutral, no jewellery, no specific
  ethnicity) holding a small survey-orange flagged pin between thumb
  and index finger, about to place it. Below the pin, a small printed
  label on the chart reads `vol-0467...` in monospace.
- *Foreground layer*: bottom right, the wordmark **`diskscan`** small,
  in editorial serif. Bottom left, a tiny compass rose.

**Lighting**: warm tungsten from upper left; the back of the hand
catches a soft highlight.

**Palette emphasis**: parchment + deep ink + a focal survey-orange
flag.

**The feeling**: the moment of discovery. The pin is going in. You,
the operator, are the one placing it.

**Anti-patterns**: photorealism of hands (they go wrong); multiple
hands; cluttered tabletop; logos in the background.

**The full prompt**:

> Editorial pen-and-ink illustration in deep charcoal (`#1A1815`) on
> warm parchment cream (`#F2EAD7`). Centred in the frame, a single
> illustrated hand, palm side down, three-quarter view, drawn with
> varied-weight ink linework — no jewellery, no detailed anatomy,
> simple and unfussy. The fingers hold a small triangular pin with a
> survey-orange (`#D4633A`) flag, suspended above a labelled point on
> a half-folded topographic chart. A small monospace label beneath the
> pin reads `vol-0467...`. Warm tungsten light from upper left, the
> back of the hand catching a soft highlight. The wordmark **diskscan**
> appears small in editorial serif at bottom right; a small compass
> rose at bottom left. Slight paper grain. The moment captured is just
> before the pin lands. 1200×630.

---

## Image 04 — The Square Brand Tile

**Purpose**: README header, app-icon-style usage, square social
thumbnail. The single most reusable identity image.

**Aspect / dimensions**: 1:1 — 1024×1024.

**One-line idea**: a stylised cross-section of a hard disk reimagined
as a geological core sample.

**Layered composition**

- *Background layer*: parchment cream, full bleed.
- *Midground layer*: centred, a vertical cylinder — a geological core
  sample about three quarters the height of the frame — drawn in
  pen-and-ink. The cylinder is divided into clearly labelled strata,
  each a different texture (hatching, stippling, smooth ink wash):
  from the top down — *root partition*, *application data*, *caches*
  (thicker), *logs* (thicker), *journal*, *bedrock*. A single
  survey-orange flag with a thread tied to it is planted at the
  *caches* stratum, the thread crossing the right margin out of
  frame.
- *Foreground layer*: nothing. The cross-section is the whole image.
  Optional: a tiny ruler scale running up the left edge of the
  cylinder, in monospace numbers.

**Lighting**: flat even daylight. No drama. The cylinder is a
specimen on a plate.

**Palette emphasis**: parchment + deep ink; one survey-orange flag.
Optional touch of brass in the ruler scale.

**The feeling**: specimen-jar precision. The product is a small,
beautifully made instrument.

**Anti-patterns**: 3D perspective, glossy texture, computer/hard-disk
imagery, futuristic styling, app-icon rounded corners.

**The full prompt**:

> Editorial pen-and-ink scientific illustration on warm parchment cream
> paper (`#F2EAD7`). Centred vertically, a tall geological core sample
> cylinder takes up three quarters of the frame, drawn in deep
> charcoal ink (`#1A1815`) with varied techniques — diagonal hatching,
> stippling, smooth wash — for six labelled strata from top to bottom:
> *root partition*, *application data*, *caches*, *logs*, *journal*,
> *bedrock*. The *caches* and *logs* strata are visibly thicker than
> the others. A small survey-orange (`#D4633A`) triangular flag with
> a fine black thread is planted at the *caches* stratum; the thread
> extends to the right edge of the frame and exits. A monospace ruler
> scale in faint brass (`#B8893A`) runs up the left side of the
> cylinder. Flat even daylight, no shadows. The cylinder reads as a
> specimen in a naturalist's plate. Slight paper grain. 1024×1024.

---

## Image 05 — Feature: Scanning in Motion

**Purpose**: feature card in the README and on the landing page,
illustrating the core action of *scanning*.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: a single sweep of warm light moving left-to-right
across a stratified terrain, a soft phosphor afterglow trailing.

**Layered composition**

- *Background layer*: a wide horizontal cross-section of stratified
  ground, pen-and-ink, taking up the full width and the lower 60%.
  Strata labelled in monospace.
- *Midground layer*: a soft luminous vertical band of warm survey-
  orange light at roughly 70% of the way across the frame, like a
  scanning beam. To its left, the strata are fully drawn in deep ink;
  to its right, the strata are present but rendered in much fainter
  ink as if still being uncovered. The band has a subtle gradient
  trail to the left, like phosphor decay.
- *Foreground layer*: nothing in front; the action is on the surface
  itself.

**Lighting**: the scan band is the only light source. The surrounding
paper holds its own warm light.

**Palette emphasis**: deep ink left of the band; pale ink right of
the band; survey-orange in the band itself.

**The feeling**: orderly, methodical progress. Not urgent. The
scanner is patient.

**Anti-patterns**: laser red, sci-fi blue beams, radial scan circles
(too sonar-cliché), pixelated/digital effects.

**The full prompt**:

> Wide editorial illustration on warm parchment cream (`#F2EAD7`), 3:2
> aspect. A horizontal geological cross-section of stratified ground
> fills the lower 60% of the frame, drawn in pen and ink. Labels in
> humanist monospace identify each stratum: *user data*, *caches*,
> *logs*, *docker overlay*, *journal*, *bedrock*. Roughly 70% across
> the frame from the left, a single vertical band of luminous warm
> survey orange (`#D4633A`) sweeps the terrain — soft-edged, about 80
> pixels wide, with a faint gradient trail to the left like phosphor
> afterglow. To the left of the band the strata are drawn at full
> deep-charcoal (`#1A1815`) ink weight; to the right of the band the
> same strata appear in much fainter pale ink, as if still being
> uncovered by the sweep. No additional light source. The image
> conveys patient, methodical progress, not urgency. 1500×1000.

---

## Image 06 — Feature: Categorisation

**Purpose**: illustrates how findings are sorted into categories
(caches, backups, logs, docker, etc.). Goes next to the
`categories` section of the README.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: an archive wall of labelled drawers, each ajar by
a different amount, lit from the front.

**Layered composition**

- *Background layer*: a wall of small, square wooden drawers — like a
  natural history museum specimen cabinet or a library card catalogue
  — filling the frame in a grid roughly 7 wide × 5 tall.
- *Midground layer*: each drawer has a small brass-framed label slot
  with an editorial-serif label: *cache_npm*, *cache_go_build*,
  *journal*, *docker_state*, *backups*, *vendored_deps*,
  *build_artifact_python*, *logs*, *apt_lists*, *kernels*, and so on
  — roughly 35 labels visible. Several drawers are pulled out by
  different amounts. The largest pulls are *cache_npm*,
  *journal*, *docker_state* — and inside each you can just see the
  edge of contents (folded paper, a small spool, a wax-paper packet).
- *Foreground layer*: at lower right, a small clipboard rests with a
  monospace tally: `total reclaimable: 3.9 GB`. A pencil lies beside
  it.

**Lighting**: even, soft, warm — like museum case lighting from
above.

**Palette emphasis**: deep ink on warm wood tones; one survey-orange
ribbon hanging from the most-pulled drawer.

**The feeling**: everything has a place. The chaos has already been
sorted; you just have to choose what to take out.

**Anti-patterns**: filing cabinets (too office), digital folders, drag
shadows, sci-fi storage pods.

**The full prompt**:

> Editorial illustration, 3:2 aspect, of a wall of small wooden
> specimen drawers in a 7×5 grid, like a natural history museum
> cabinet or a library card catalogue, rendered in fine pen-and-ink
> with subtle warm wood-tone wash. Each drawer has a small brass-
> framed label slot bearing a monospace label — visible labels
> include *cache_npm*, *cache_go_build*, *journal*, *docker_state*,
> *backups*, *vendored_deps*, *build_artifact_python*, *logs*,
> *apt_lists*, *kernels*, *coredumps*, *snap_mounts*, *tmp_dir*. The
> drawers are pulled out by different amounts; *cache_npm*,
> *journal*, and *docker_state* are pulled the most — inside each
> the edge of contents is just visible. A single survey-orange
> (`#D4633A`) ribbon hangs from the *cache_npm* drawer. At lower
> right a small clipboard rests with a monospace tally — *total
> reclaimable: 3.9 GB* — and a pencil beside it. Lighting soft and
> even from above, like museum case lighting. Atmosphere of patient
> archival sorting. 1500×1000.

---

## Image 07 — Feature: Agent-Readable Output

**Purpose**: illustrates the core differentiator — `diskscan` is
designed for AI agents to read.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: a bound field report being slid across a table
toward a waiting mechanical hand.

**Layered composition**

- *Background layer*: a workbench surface, parchment warm, slight
  grain.
- *Midground layer*: a softbound field report — square corners, a
  small label panel reading *FIELD SURVEY — VOL.1* in serif, and
  below it a monospace stamp `schema_version: 1.0`. The report is
  positioned mid-slide across the bench. A few corners of paginated
  tables and bar-marks are visible peeking from the edges.
- *Foreground layer*: from the right edge, an articulated brass-and-
  steel mechanical hand extends in to receive the report — period
  steampunk-tinged but restrained, like an actual scientific
  apparatus rather than a sci-fi robot. The hand is poised mid-
  reach, three fingers and a thumb visible, brass joints catching a
  warm highlight. Behind the hand, off the right edge of the frame,
  you can sense an unseen mechanism (a few cables, a panel edge).

**Lighting**: warm tungsten from above-left; the mechanical hand
catches a brass highlight; the report sits in even light.

**Palette emphasis**: parchment + deep ink + brass + survey-orange
in the stamp on the report cover.

**The feeling**: collaboration. The agent isn't a threat; it's an
assistant being handed a well-prepared brief.

**Anti-patterns**: glowing humanoid robots, anime aesthetics, "AI"
neon, screens with code, blue HUD overlays.

**The full prompt**:

> Editorial illustration, 3:2 aspect, on warm parchment-cream
> background (`#F2EAD7`). A softbound field report lies mid-slide
> across a wooden workbench, drawn in fine pen-and-ink. The cover
> reads *FIELD SURVEY — VOL.1* in editorial serif and below it a
> small monospace stamp *schema_version: 1.0* in survey orange
> (`#D4633A`). Pages of paginated tables and bar-marks peek from
> the edges. From the right side of the frame, an articulated brass-
> and-steel mechanical hand reaches in to receive the report —
> restrained scientific-apparatus style rather than sci-fi, with
> visible brass joints (`#B8893A`) catching a warm highlight, three
> fingers and a thumb poised mid-reach. Behind the hand, suggested
> off-frame, a few cables and a panel edge hint at the mechanism it
> belongs to. Warm tungsten light from upper left. Atmosphere of
> respectful collaboration, not menace. No screens, no glow, no
> neon. 1500×1000.

---

## Image 08 — Feature: Read-Only Safety

**Purpose**: communicates that `diskscan` looks but never touches —
critical for trust.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: an artefact under a glass cloche, examined by a
gloved hand holding a magnifier.

**Layered composition**

- *Background layer*: a dark slate (`#445566`) studio wall with very
  subtle texture; the only place in the brand where slate dominates,
  so this image reads as the "protected" image.
- *Midground layer*: a polished wooden plinth centred in the frame.
  On the plinth, a clear glass cloche (bell-jar) under which sits a
  small folded chart bound with a survey-orange ribbon.
- *Foreground layer*: at lower right, a gloved hand (cotton, white)
  holds a brass magnifying glass at a respectful distance from the
  cloche; the lens is angled toward the artefact but no glass-on-
  glass contact. A small placard beside the plinth reads in editorial
  serif: *EXAMINE — DO NOT TOUCH*.

**Lighting**: a single focused warm spot from above-right, falling
on the cloche and the magnifier; the rest of the scene recedes into
slate shadow.

**Palette emphasis**: slate dominant, deep ink, brass on the
magnifier, survey-orange on the ribbon and placard accent.

**The feeling**: reverence. The data is precious; we observe, we do
not disturb.

**Anti-patterns**: lock-and-key clichés, padlocks, shields, "secure"
badges, fingerprint scanners.

**The full prompt**:

> Editorial illustration, 3:2 aspect, in a darker register than the
> rest of the brand. Background: a slate-blue (`#445566`) studio
> wall with very subtle linen texture. Centred in the frame, a
> polished wooden plinth supports a clear glass cloche. Under the
> cloche, a small folded chart bound with a survey-orange
> (`#D4633A`) ribbon. At lower right, a single hand wearing a white
> cotton conservator's glove holds a brass-handled (`#B8893A`)
> magnifying glass at a respectful distance from the cloche; the
> lens is angled toward the artefact but does not touch the glass.
> Beside the plinth, a small placard in editorial serif reads
> *EXAMINE — DO NOT TOUCH*. A single focused warm tungsten spot
> falls from above-right onto the cloche and the magnifier; the
> rest of the scene recedes into slate shadow. Atmosphere of museum
> reverence. No padlocks, no shields, no security iconography.
> 1500×1000.

---

## Image 09 — Feature: Compliance & Audit Trail

**Purpose**: illustrates the safety/compliance properties
documented in SAFETY.md and exposed via dry-run, checksum
verification, etc.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: a leather-bound ledger open to a neatly ruled
page recording every step, with a sealed wax stamp visible.

**Layered composition**

- *Background layer*: a quiet wood-grain desk surface, warm.
- *Midground layer*: an open leather ledger — dark oxblood cover
  partially visible to the right — its left page covered in
  neatly handwritten ruled entries in monospace ink: timestamps,
  short verbs, hashes. Entries include `09:14:23 PRE-FLIGHT
  ok`, `09:14:24 DESCRIBE-VOL ok vol-0467…`, `09:14:31
  MODIFY-VOL → 50G`, `09:15:02 GROWPART ok`, `09:15:04
  RESIZE2FS ok`. The right page shows a column of `sha256`
  hashes in faint brass ink, each beside a filename in monospace.
- *Foreground layer*: bottom-right corner of the ledger has a red
  wax seal pressed into it with a small ornate "D" sigil. A brass
  fountain-pen rests across the spine.

**Lighting**: a warm reading lamp from upper left; the ledger is
the brightest thing in the frame; the surroundings fall to a soft
warm shadow.

**Palette emphasis**: parchment, deep ink, brass, a single oxblood
(deeper than survey orange) only in the wax seal.

**The feeling**: every step accounted for. Quietly proud
discipline.

**Anti-patterns**: green-on-black terminal screenshots, checkmark
badges, "ISO 27001" graphics, blockchain visuals.

**The full prompt**:

> Editorial illustration, 3:2 aspect, of an open leather-bound
> ledger laid flat on a warm wood-grain desk (`#1A1815` linework
> on `#F2EAD7` page). The oxblood leather cover is partially
> visible to the right. The left ledger page shows neatly
> handwritten ruled entries in humanist monospace ink:
> `09:14:23 PRE-FLIGHT ok`, `09:14:24 DESCRIBE-VOL ok
> vol-0467…`, `09:14:31 MODIFY-VOL → 50G`, `09:15:02 GROWPART
> ok`, `09:15:04 RESIZE2FS ok`. The right page shows a column
> of sha256 hashes in faint brass ink (`#B8893A`), each beside a
> filename. At bottom-right of the ledger, a small red wax seal
> with an ornate "D" sigil is pressed into the paper. A brass
> fountain-pen rests across the spine. Warm reading-lamp light
> from upper left; surroundings fall to soft warm shadow.
> Atmosphere of disciplined accounting. No checkmark badges, no
> screens, no compliance-cliché iconography. 1500×1000.

---

## Image 10 — Use Case: Finding Waste

**Purpose**: tells the most relatable story — the surprise of
discovering accumulated junk.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: an archaeological dig site in cross-section,
revealing layers of forgotten things from different eras.

**Layered composition**

- *Background layer*: a vertical cross-section of soil and rock
  about three-quarters of the frame height, drawn in pen-and-ink
  with strata clearly labelled (*recent*, *2024*, *2023*, *2022*,
  *deep history*).
- *Midground layer*: embedded in the strata, partially excavated
  artefacts representing forgotten data — drawn small and detailed:
  a 2024-stratum cluster of *node_modules* folders rendered as
  miniature scrolls; in 2023, a fossilised *backup tarball*
  rendered as an ammonite shell; in 2022, a forgotten *journal
  log* as a clay tablet; in deep history, a *core dump* as a
  pottery shard. Each artefact has a tiny tag tied to it with
  string, labelled in monospace.
- *Foreground layer*: at the lip of the dig, a small brush and a
  trowel lie crossed; a clipboard rests beside them with a
  handwritten note: *5.2 GB of finds — review before crating*.

**Lighting**: warm afternoon side-light raking down into the dig,
casting long soft shadows on the inset artefacts.

**Palette emphasis**: parchment paper, deep ink linework, slate in
the deeper strata, survey-orange on the tags hanging from artefacts.

**The feeling**: gentle revelation. The clutter has been here
longer than you realised, and someone patient has labelled it for
you.

**Anti-patterns**: cartoonish dinosaur fossils, jokey clutter
images, photographic dig sites, treasure chests, dollar signs.

**The full prompt**:

> Editorial pen-and-ink illustration, 3:2 aspect, on warm
> parchment paper (`#F2EAD7`). A vertical cross-section of soil
> and rock fills three quarters of the frame height; deeper
> strata use slate-blue (`#445566`) ink, upper strata use deep
> charcoal (`#1A1815`). Strata are labelled in humanist
> monospace: *recent*, *2024*, *2023*, *2022*, *deep history*.
> Embedded in the strata, partially excavated, are small detailed
> artefacts representing forgotten data: a cluster of miniature
> scrolls in the 2024 stratum labelled `node_modules`; a fossilised
> ammonite shell in 2023 labelled `backup.tar.gz`; a clay tablet
> in 2022 labelled `journal.log`; a pottery shard in deep history
> labelled `core.dump`. Each artefact has a tiny tag tied with
> string and lettered in monospace; each tag is the only survey-
> orange (`#D4633A`) element in the image. At the lip of the dig
> a small brush and a trowel lie crossed; a clipboard rests beside
> them with a handwritten note in serif italic: *5.2 GB of finds
> — review before crating*. Warm afternoon side-light from the
> right rakes down into the dig, casting long soft shadows.
> Atmosphere of gentle, dignified revelation. 1500×1000.

---

## Image 11 — Use Case: Docker / System Layers

**Purpose**: illustrates how `diskscan` surfaces docker overlay
state, journals, snap mounts — the system stuff usually hidden.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: an exploded technical drawing of a stacked
container system, each layer pulled out and labelled.

**Layered composition**

- *Background layer*: drafting-white background with very faint
  blueprint-style grid lines barely visible.
- *Midground layer*: a centred exploded isometric drawing of six
  stacked rectangular "trays" pulled apart vertically with thin
  dotted assembly lines connecting them. Each tray is labelled in
  monospace at the right edge: *running image (active)*,
  *image layer (active)*, *image layer (dangling)*, *volume
  (used)*, *volume (orphaned)*, *build cache*. The dangling
  layer and orphaned volume each have a small survey-orange
  tag clipped to them.
- *Foreground layer*: bottom right, a small table reading in
  monospace:
  ```
  reclaimable: 366 MB
  in use:      831 MB
  ```

**Lighting**: even, flat, technical-drawing style. No drama.

**Palette emphasis**: drafting-white, deep ink, slate for
shadow planes, survey-orange tags on the disposable layers.

**The feeling**: clarity about a normally opaque system. "Oh, *now*
I see what's where."

**Anti-patterns**: photoreal Docker whale logo, container ship
imagery, blue corporate styling, 3D renders with reflections.

**The full prompt**:

> Editorial technical-drawing illustration, 3:2 aspect, on
> drafting-white background (`#FAF7EE`) with very faint
> blueprint-grid linework barely visible. Centred in the frame,
> an exploded isometric drawing of six rectangular trays pulled
> apart vertically with thin dotted assembly lines connecting
> them, in deep charcoal ink (`#1A1815`) with slate-blue
> (`#445566`) shadow planes. Each tray is labelled in humanist
> monospace at its right edge: *running image (active)*,
> *image layer (active)*, *image layer (dangling)*,
> *volume (used)*, *volume (orphaned)*, *build cache*. The
> *dangling* layer and the *orphaned volume* each have a small
> survey-orange (`#D4633A`) paper tag clipped to them — the only
> warm colour in the image. At the bottom right, a small
> monospace table reads *reclaimable: 366 MB / in use: 831 MB*.
> Atmosphere of patient technical clarity, like an old
> automotive service manual. No 3D reflections, no glossy
> rendering, no Docker mascots. 1500×1000.

---

## Image 12 — Use Case: Cleanup Recommendation

**Purpose**: depicts the final step — the curated, considered
suggestion. Goes in the README near the action plan section.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: a small typed report on a desk, three items
checked, with quiet space around it.

**Layered composition**

- *Background layer*: a wide expanse of empty workbench, warm,
  uncluttered — the negative space is the point.
- *Midground layer*: at centre-left of the frame, a single typed
  page on warm paper with the heading *RECOMMENDED ACTIONS* in
  editorial serif. Below it, a numbered list of about eight items
  in monospace; the first three have a small survey-orange tick
  drawn beside them, the rest are unchecked. Sample items
  legible: `1. ✓ go clean -cache  (700 MB)`, `2. ✓ npm cache
  clean --force  (653 MB)`, `3. ✓ remove old claude binaries
  (458 MB)`, `4.   journalctl --vacuum-size=200M  (900 MB)`,
  `5.   docker image prune -a  (366 MB)`.
- *Foreground layer*: bottom right, a brass fountain-pen capped,
  resting at an angle. Above the page, a small handwritten note
  in serif italic: *safe tier — re-evaluate the rest after.*

**Lighting**: warm soft daylight from upper right, the page
brightest, the workbench falling to gentle warm shadow at the
edges.

**Palette emphasis**: parchment dominant; deep ink; three survey-
orange ticks; one brass detail on the pen.

**The feeling**: considered choices, not pressure. The reader is
in control; the tool only suggests.

**Anti-patterns**: red urgency markers, "DELETE NOW" callouts,
overlapping callout bubbles, busy infographics.

**The full prompt**:

> Editorial illustration, 3:2 aspect, on warm parchment cream
> (`#F2EAD7`). A wide uncluttered workbench fills the frame, the
> negative space deliberate. At centre-left of the frame, a single
> typed page rests on the bench. The page heading in editorial
> serif reads *RECOMMENDED ACTIONS*. Below it, a numbered list of
> eight items in humanist monospace, the first three with a small
> survey-orange (`#D4633A`) ink tick drawn next to them, the rest
> unchecked. Visible entries include:
> *1. ✓ go clean -cache  (700 MB)*,
> *2. ✓ npm cache clean --force  (653 MB)*,
> *3. ✓ remove old claude binaries  (458 MB)*,
> *4.   journalctl --vacuum-size=200M  (900 MB)*,
> *5.   docker image prune -a  (366 MB)*.
> At bottom right, a capped brass fountain-pen rests at an angle.
> Above the page, a small handwritten note in serif italic:
> *safe tier — re-evaluate the rest after.* Warm soft daylight
> from upper right; the page is the brightest element; the
> workbench falls to gentle warm shadow at the edges. Atmosphere
> of calm, considered choices — no urgency, no red markers, no
> infographic clutter. 1500×1000.

---

## Image 13 — Persona: The Operator at Work

**Purpose**: the human-scale moment — the engineer who reaches for
this tool. The only image in the set with a person.

**Aspect / dimensions**: 16:9 — 1920×1080.

**One-line idea**: photographed from behind and to the side, the
operator's hands on a small notebook beside a single warm lamp.

**Layered composition**

- *Background layer*: a softly out-of-focus home-office or small
  workshop at night — bookshelves, a plant, a darkened window
  reflecting the lamp. Deeply blurred, low contrast.
- *Midground layer*: the back-and-side three-quarter view of a
  single person seated at a desk, only the shoulders, forearms,
  and hands clearly visible. The person is wearing a plain
  long-sleeved shirt (any neutral colour, no logos), no jewellery.
  On the desk: a small open notebook, pen, a coffee cup in a
  handmade ceramic, and a single small wireless keyboard. No
  laptop screen is visible in the frame — the screen is
  *implied* by the warm glow on the person's face from off-frame
  upper right.
- *Foreground layer*: in close foreground at the left edge, the
  warm tungsten lamp itself, slightly defocused, providing the
  bulk of the warm light. A small handwritten note on the
  notebook is just legible: *81% — find the leak.*

**Lighting**: warm tungsten + an unseen monitor glow from upper
right; everything else in deep warm shadow.

**Palette emphasis**: warm tungsten over deep brown shadow; no
survey-orange in this image — the warmth comes from real light,
not from brand accent.

**The feeling**: solitary, focused, capable. This is the moment
of *I'm going to figure this out*.

**Anti-patterns**: gendered/ethnic specificity (faces should not
be visible), gaming-RGB lighting, "hacker in hoodie" cliché,
energy drinks, multiple monitors, mechanical keyboard side glow.

**The full prompt**:

> Editorial documentary photograph, 16:9 aspect, taken at night
> in a quiet home office. Three-quarter back-and-side view of a
> single person seated at a wooden desk — only shoulders,
> forearms, and hands clearly visible, face out of frame and
> indistinct. They wear a plain long-sleeved shirt, no logos, no
> jewellery. On the desk: a small open notebook with a
> handwritten note just legible in serif italic — *81% — find
> the leak.* — a fountain pen, a handmade ceramic coffee cup,
> and a small wireless keyboard. No laptop screen is visible in
> frame; warm screen-glow lights the person's face implicitly
> from off-frame upper right. In the close foreground at left,
> a slightly defocused warm tungsten desk lamp is the dominant
> light source. The background is a softly out-of-focus room —
> bookshelves, a plant, a darkened window reflecting the lamp.
> Deep warm shadows throughout; no neon, no RGB, no gaming
> aesthetic. Atmosphere of solitary, capable focus. 1920×1080.

---

## Image 14 — Tone: Transparency

**Purpose**: a quieter mood image used in section dividers and
between paragraphs in long documentation. Communicates that
nothing is hidden.

**Aspect / dimensions**: 3:2 — 1500×1000.

**One-line idea**: a glass slide on a microscope stage, with the
specimen clearly resolved through the lens.

**Layered composition**

- *Background layer*: a calm, neutral linen drape on a tabletop —
  warm, low texture, recessive.
- *Midground layer*: a brass scientific microscope at three-
  quarter view, centred slightly left in the frame, drawn in
  pen-and-ink with subtle wash. On its stage sits a glass slide.
- *Foreground layer*: above and slightly to the right, a
  magnified view of the slide is shown as a circular vignette
  inset in the upper right of the frame, drawn larger — inside
  the circle, a tidy diagram of the disk's structure (a small
  cross-section like Image 04, much simpler), every region
  visible and labelled in monospace. A thin pen-line connects
  the slide to the vignette like a callout.

**Lighting**: even daylight from the front; the vignette inset
slightly brighter than the rest.

**Palette emphasis**: linen warm neutral; deep ink; brass on the
microscope; no survey-orange.

**The feeling**: nothing is being hidden; the instrument and the
view through it are both visible.

**Anti-patterns**: dramatic spotlight on the microscope, sci-fi
DNA helix in the slide, glowing slide, scientific cliché.

**The full prompt**:

> Editorial pen-and-ink illustration with subtle wash, 3:2
> aspect, on warm linen-neutral background. Centre-left of the
> frame, a brass scientific microscope at three-quarter view
> rendered in deep charcoal ink (`#1A1815`) with brass detail
> (`#B8893A`) on the body and stage. A glass slide sits on the
> stage. Upper-right of the frame, a circular vignette inset
> shows the magnified view of the slide: a tidy simplified
> cross-section diagram of disk strata with each region labelled
> in humanist monospace. A thin pen-line connects the slide on
> the stage to the vignette as a callout. Even soft daylight
> from the front; the inset vignette is slightly brighter than
> the rest of the image. No survey-orange in this image; the
> warmth comes from brass and the linen background. Atmosphere
> of calm transparency. 1500×1000.

---

## Image 15 — Motif: The Self-Improving Loop

**Purpose**: a small, repeatable motif image that captures the
dogfooding workflow (P0 → P7 → P0 in `AGENT_WORKFLOW.md`). Used
as a section divider, social tile, and small icon.

**Aspect / dimensions**: 1:1 — 1024×1024.

**One-line idea**: a hand-drawn circular diagram of seven labelled
arcs, like a compass face, with one arc highlighted.

**Layered composition**

- *Background layer*: parchment cream, full bleed.
- *Midground layer*: a single large circular diagram centred in
  the frame, about 70% of the frame width, drawn in deep ink
  with the precision of an antique compass face. The circle is
  divided into eight equal arcs labelled in editorial serif at
  the outer edge: *prepare, scan, analyse, recommend, confirm,
  execute, verify, improve*. Thin inward radial lines mark each
  division. At the centre of the circle, a small octagonal cartouche
  contains the wordmark *diskscan* in monospace.
- *Foreground layer*: one of the arcs — *improve* — is filled
  with a faint survey-orange wash, as if the loop has just
  passed through that station. A small inset arrowhead at the
  edge of the *improve* arc indicates the circulation direction
  (clockwise, with intent).

**Lighting**: flat even daylight. No drama.

**Palette emphasis**: parchment + deep ink + one survey-orange
arc; a touch of brass on the cartouche border.

**The feeling**: a steady, repeating practice. Not novelty —
craft.

**Anti-patterns**: infinity-loop arrow icons, "agile" cycle
diagrams, gradient rings, neon glow.

**The full prompt**:

> Editorial pen-and-ink diagram, 1:1 aspect, on warm parchment
> cream (`#F2EAD7`). Centred in the frame, a single large
> circular diagram about 70% of the frame width, drawn in deep
> charcoal ink (`#1A1815`) with the precision of an antique
> compass face. The circle is divided into eight equal arcs by
> thin inward radial lines, each arc labelled in editorial serif
> at the outer edge: *prepare, scan, analyse, recommend, confirm,
> execute, verify, improve*. At the centre, a small octagonal
> brass-bordered (`#B8893A`) cartouche contains the wordmark
> *diskscan* in humanist monospace. One arc — *improve* — is
> filled with a faint survey-orange (`#D4633A`) wash, as if the
> loop has just passed through that station. A small ink
> arrowhead at the edge of the *improve* arc indicates clockwise
> circulation. Flat even daylight. Atmosphere of a calm, steady,
> repeating practice — disciplined craft, not novelty.
> 1024×1024.

---

# Image checker (notes for the reshape pipeline)

The accompanying image-shape checker should enforce these contracts:

1. **Aspect ratio**: each generated file's actual aspect must equal the
   declared aspect in its brief within ±0.5%. If outside, pad with
   parchment cream (`#F2EAD7`) on the smallest dimension; do not crop
   without operator confirmation — these are composed images and
   cropping can amputate the focal subject.
2. **Pixel dimensions**: each file should land at the canonical pixel
   target ± 64 px. If smaller, upscale via a slow integer-multiple
   pass; if larger, downscale via Lanczos.
3. **Dominant palette**: at least 65% of the pixels in the histogram
   should fall inside the brand palette envelope (`±10` in each LAB
   channel from `#F2EAD7`, `#1A1815`, `#445566`, `#D4633A`, `#B8893A`,
   `#E8DEC4`, `#FAF7EE`). If not, route the image to a "review" tray
   rather than auto-correcting — palette drift usually means the
   composition is off too.
4. **No baked-in text** other than the labels explicitly called out in
   the brief. If the model has hallucinated extra text — common with
   serif-on-paper looks — flag and regenerate.
5. **Survey-orange budget**: in any image, survey-orange (`#D4633A`)
   should occupy between 0% and 3% of the pixel area. Above 3% reads
   as garish and should regenerate; this is the single most common
   failure mode and should be the first check.

The fifteen images together form a small, coherent atlas. If they
arrive feeling like the same person made them, on the same
afternoon, in the same studio — we've succeeded.
