# Project X — Design Language System (DLS) & i18n Specification (v2.2)

## 1. Visual Direction & Architectural Rules

- **Primary Aesthetic:** **Pure Swiss-editorial minimalism** — oversized, confident `Arimo` typography, **100% sharp square (`0px`) corners**, generous architectural whitespace, flat `1px` hairline grid dividers, and high-contrast solid-black anchor blocks.
- **Unified Editorial Density Everywhere:** Every route across Core, Gate, POS, and Admin uses **one unified editorial density** (no `compact` desk mode). Generous breathing room and uniform spacing apply consistently across all pages.
- **Single Vertical Alignment Axis:** Top Navigation Bar, Contextual Sub-Navigation Bar, and `<main>` page content MUST share the exact same container (`max-w-[1440px] mx-auto px-6 sm:px-10 lg:px-14`). Individual pages must **never** add conflicting outer `max-w-*` or outer `px-*` overrides that shift the left/right gutter between pages.
- **Zero Nested Cards:** Never wrap a bordered component (like `StatMetric`) inside another bordered `Card`. Use flat `1px` hairline grids (`MetricGrid`) for KPIs.

---

## 2. Typography

- **Primary Typeface:** **`Arimo`** (`400`, `500`, `600`, `700` via Google Fonts) — crisp neo-grotesque Swiss sans-serif for all headlines, body copy, navigation, and controls.
- **Monospace Typeface:** **`JetBrains Mono`** (`400`, `500`, `600`, `700` via Google Fonts, replacing `IBM Plex Mono`) — crisp geometric monospace strictly for 6-digit gate codes, GST invoice numbers, currency columns (`tabular-nums`), timestamps, and thermal receipts.

### Type Scale (`frontend/src/lib/dls/tokens.ts` & `tokens.css`)

| Token | Desktop Size | Mobile Size | Weight | Line Height | Letter Spacing | Usage |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `monumental` | `116px` (`7.25rem`) | `56px` (`3.5rem`) | `700` | `0.94` | `-0.055em` | Flagship Auth hero display |
| `display` | `72px` (`4.5rem`) | `40px` (`2.5rem`) | `700` | `1.00` | `-0.045em` | Hero headings, dashboard titles |
| `h1` | `52px` (`3.25rem`) | `32px` (`2rem`) | `700` | `1.05` | `-0.035em` | Page titles (`PageHeader`) |
| `h2` | `32px` (`2rem`) | `24px` (`1.5rem`) | `700` | `1.12` | `-0.025em` | Major section headings |
| `h3` | `20px` (`1.25rem`) | `18px` (`1.125rem`) | `600` | `1.25` | `-0.015em` | Panel titles, modal titles |
| `kpi` | `56px` (`3.5rem`) | `36px` (`2.25rem`) | `700` | `1.00` | `-0.04em` | Oversized KPI figures (`tabular-nums`) |
| `body-lg` | `17px` (`1.0625rem`) | `16px` (`1rem`) | `400` | `1.60` | `-0.005em` | Editorial subtitles, onboarding copy |
| `body` | `15px` (`0.9375rem`) | `15px` (`0.9375rem`) | `400` | `1.55` | `0em` | Standard UI copy, table cells, form values |
| `body-sm` | `13px` (`0.8125rem`) | `13px` (`0.8125rem`) | `400` | `1.45` | `0em` | Helper text, secondary metadata |
| `eyebrow` | `11px` (`0.6875rem`) | `11px` (`0.6875rem`) | `700` | `1.20` | `+0.09em` | Uppercase section kickers, KPI labels |

---

## 3. Color System (Light, High-Contrast, Restrained)

| Role | CSS Token | Hex | Usage |
| :--- | :--- | :--- | :--- |
| Canvas | `--dls-bg-canvas` | `#FFFFFF` | Primary page canvas |
| Surface Subtle | `--dls-bg-subtle` | `#FAFAFA` | Sub-nav bar, inset panels, secondary strips |
| Surface Hover | `--dls-bg-hover` | `#F1F1F3` | Interactive row/option hover states |
| Hairline Border | `--dls-border` | `#E6E6E9` | Default `1px` structural borders (zero card shadows) |
| Strong Border | `--dls-border-strong` | `#C8C8D0` | Inputs, dropdown triggers, active hairlines |
| Ink Primary | `--dls-ink-primary` | `#0A0A0B` | Display headlines, body copy, primary actions |
| Ink Secondary | `--dls-ink-secondary` | `#4E525B` | Descriptions, form labels, secondary text |
| Ink Muted | `--dls-ink-muted` | `#8A8E98` | Placeholders, editorial contrast phrases, timestamps |
| Primary CTA / Anchor | `--dls-action-bg` | `#0A0A0B` | Primary buttons & inverted spotlight metric blocks (hover `#232428`, text `#FFFFFF`) |
| Editorial Accent | `--dls-accent` | `#E85D2A` | Terracotta/clay accent (hover `#CF4E1F`, soft `#FFF3EE`) |
| Signal OK | `--dls-ok` | `#0E7C5B` | Approved, live, paid, online (soft `#E8F6F1`) |
| Signal Warn | `--dls-warn` | `#B45309` | Pending, polling, offline queue (soft `#FEF5E7`) |
| Signal Danger | `--dls-danger` | `#C81E3A` | Rejected, blocked, destructive actions (soft `#FDECEF`) |

---

## 4. Square Geometry, Locked Control Heights & Layout Rhythm

- **All-Square Corners (`0px` Everywhere):**
  - `--dls-radius: 0px` across ALL buttons, inputs, custom dropdowns, cards, badges, avatars, tabs, modals, and drawers. Zero rounded-pill or mixed `2px`/`4px`/`16px` borders.
- **Locked Control Height Scale (Strict Alignment Across Every Row):**
  - `--dls-control-sm: 36px` (`h-9`) — secondary inline row buttons/tags
  - `--dls-control-md: 44px` (`h-11`) — **universal default** for `Button`, `Input`, custom `Select`, top-bar workspace selector, top-bar avatar (`44px × 44px`), and toolbar `Badge` (`size="md"`) so every control in a horizontal bar aligns to the exact same `44px` height!
  - `--dls-control-lg: 52px` (`h-[52px]`) — hero/auth primary CTAs and large inputs.
- **Uniform Page Spacing & Gutters (`4px` base grid):**
  - Shared outer container (Top Nav, Sub-Nav, `<main>`): `max-w-[1440px] mx-auto px-6 sm:px-10 lg:px-14`.
  - Main vertical padding: `pt-12 pb-24`.
  - Major section gap: `64px` (`space-y-16`).
  - Card internal padding: `32px` (`p-8`) default across all pages.
  - Grid gutters: `24px` (`gap-6`) for standard grids, `0px` with `1px` shared hairlines for `MetricGrid` (max 3–4 columns on desktop).
- **Navigation Shell:** Full-width horizontal Top Bar (`h-20`, `bg-white`, `1px` bottom border) + Contextual Horizontal Sub-Nav (`h-12`, `bg-[#FAFAFA]`, `1px` bottom border) when inside Core, Gate, or POS.
- **Custom Cross-Platform Dropdown (`Select.svelte`):** Never render raw OS-native `<select>` popups. `Select.svelte` MUST render a custom, accessible, square (`0px`) listbox popover (`role="combobox"` / `role="listbox"`, keyboard arrows/Enter/Escape, click-outside close, exact `44px` trigger height, `16px` horizontal padding, crisp SVG chevron, and identical styling across macOS, Windows, Linux, iOS, and Android).
- **Big-Box Architectural Surface Grid (`160px × 160px`):**
  - `.dls-bg-grid` renders crisp `160px × 160px` hairline grid cells (`rgba(10, 10, 11, 0.055)`).
  - `.dls-bg-grid-nodes` layers razor-sharp `7px` `+` crosshairs (`rgba(10, 10, 11, 0.14)`) at grid intersections with a smooth radial mask fade.
  - `.dls-hero-wash` adds a whisper-soft `3–4%` ambient top tint. All background patterns/washes are suppressed inside `@media print`.
- **Motion & Print Preservation:** Retain `@starting-style` entry transitions, `prefers-reduced-motion`, and `@media print` rules for A4 Gate QR posters and 58mm/80mm thermal receipts.

---

## 5. DLS Folder Structure (`frontend/src/lib/dls/`)

```text
frontend/src/lib/dls/
├── tokens.ts               # Typography, 4px spacing scale, 0px square radius, locked control heights (36/44/52px), colors
├── tokens.css              # CSS custom properties (--dls-*) + typography utility classes
├── index.ts                # Barrel exports
└── components/
    ├── PageHeader.svelte   # Eyebrow + big Arimo h1/display + muted subtitle + aligned 44px action toolbar
    ├── Section.svelte      # Uniform 64px vertical rhythm section wrapper
    ├── Card.svelte         # Sharp 0px hairline-bordered surface (uniform p-8 editorial padding)
    ├── MetricGrid.svelte   # Edge-to-edge 1px hairline grid (max 3-4 cols)
    ├── StatMetric.svelte   # Borderless/cell/inverted oversized Arimo KPI
    ├── Button.svelte       # Square 0px, locked heights (36/44/52px), primary/accent/secondary/ghost/danger
    ├── Badge.svelte        # Square 0px status badge (sm: 28px inline, md: 44px toolbar-matched)
    ├── Input.svelte        # Square 0px, 44px height, uniform px-4 padding
    ├── Select.svelte       # Custom cross-platform square 0px dropdown (replaces native OS <select>)
    ├── Textarea.svelte     # Square 0px, uniform p-4 padding
    ├── Tabs.svelte         # Crisp editorial 2px underline tabs
    ├── EmptyState.svelte   # Whitespace-rich empty state
    ├── Modal.svelte        # Square 0px accessible dialog
    ├── Drawer.svelte       # Square 0px side drawer
    └── DataTable.svelte    # Clean hairline table with generous editorial row padding
```

---

## 6. Single-File Copy & Multi-Language Architecture (`frontend/src/lib/i18n/`)

- `frontend/src/lib/i18n/en.ts`: Single source of truth for **all** user-facing UI strings grouped by namespace.
- `frontend/src/lib/i18n/index.ts`: Strongly-typed `t(key, params?)` helper + `locale` store so future languages (`hi.ts`, `mr.ts`) are a 1-file drop-in.
- Zero hardcoded UI strings in `.svelte` templates.
