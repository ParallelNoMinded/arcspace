---
name: ArcSpace Design System
description: Design tokens, component rules, and visual language for the ArcSpace AI architecture platform.

colors:
  # Background surfaces
  surface-page: '#020617'
  surface-panel: '#0f172a'
  surface-elevated: '#1e293b'
  surface-card: '#050b1a'
  surface-input: '#030712'
  surface-canvas: '#04091a'
  surface-overlay: 'rgba(0, 0, 0, 0.6)'

  # Text hierarchy
  text-heading: '#ffffff'
  text-primary: '#cbd5e1'
  text-secondary: '#94a3b8'
  text-muted: '#64748b'

  # Accent tones
  accent-primary: '#06b6d4'
  accent-primary-hover: '#22d3ee'
  accent-primary-bg: 'rgba(6, 182, 212, 0.1)'
  accent-success: '#34d399'
  accent-warning: '#fbbf24'
  accent-danger: '#ef4444'

  # Borders
  border-default: '#1e293b'
  border-subtle: '#0f172a'

  # SVG Canvas
  svg-bg: '#040817'
  svg-node-fill: '#0c1328'
  svg-node-stroke: '#1e293b'
  svg-node-text: '#cbd5e1'
  svg-container-fill: 'rgba(10, 15, 37, 0.38)'
  svg-container-stroke: '#1e293b'
  svg-container-header: '#1e293b'
  svg-edge-stroke: '#1e293b'
  svg-edge-label-bg: '#050b1a'
  svg-help-bg: '#020617'

  # C4 Diagram
  c4-person-stroke: '#06b6d4'
  c4-person-fill: 'rgba(6, 182, 212, 0.08)'
  c4-container-stroke: '#34d399'
  c4-container-fill: 'rgba(52, 211, 153, 0.08)'
  c4-system-stroke: '#fbbf24'
  c4-system-fill: 'rgba(251, 191, 36, 0.08)'
  c4-database-stroke: '#a78bfa'
  c4-database-fill: 'rgba(167, 139, 250, 0.08)'
  c4-sequence-stroke: '#f472b6'
  c4-sql-table-stroke: '#38bdf8'

rounded:
  card: 0.75rem
  modal: 1rem
  panel: 0.5rem
  button: 0.5rem
  input: 0.375rem
  badge: 9999px

spacing:
  panel-x: 0.75rem
  panel-y: 0.5rem
  card-padding: 1rem
  modal-padding: 1rem
  section-gap: 1rem
  element-gap: 0.5rem
  grid-gap: 0.75rem

fonts:
  sans: Inter, system-ui, -apple-system, sans-serif
  mono: JetBrains Mono, SF Mono, 'Fira Code', monospace
  size-micro: 0.5625rem
  size-xs: 0.6875rem
  size-sm: 0.75rem
  size-base: 0.875rem
  size-lg: 1rem
  size-xl: 1.25rem
  size-2xl: 1.5rem
  size-3xl: 1.875rem
  weight-normal: 400
  weight-semibold: 600
  weight-bold: 700
---

# ArcSpace Design System

## Brand

ArcSpace is an AI-powered architecture design platform. Its visual identity is a **cosmic dashboard** — dark space-like backgrounds, cyan accent as the "AI glow", and monospaced typography for a developer tool feel.

### Archetype

- **Voice:** Technical, precise, confident. Russian UI labels for navigation, English for code/monospaced data.
- **Mood:** Immersive dark-first. Glowing accents (cyan, emerald) against deep navy/indigo backgrounds.
- **Audience:** Solution architects, DevOps engineers, CTOs. Power users who value information density.

### Color Palette

| Role | Dark | Light | Usage |
|------|------|-------|-------|
| surface-page | `#020617` | `#f0f4f8` | Main page background |
| surface-panel | `#0f172a` | `#ffffff` | Panel, sidebar, toolbar |
| surface-elevated | `#1e293b` | `#f1f5f9` | Hover state, active tab, select background |
| surface-card | `#050b1a` | `#ffffff` | Cards, modals content area |
| surface-input | `#030712` | `#f8fafc` | Text inputs, textareas |
| surface-canvas | `#04091a` | `#f8fafc` | SVG/Diagram canvas area |
| text-heading | `#ffffff` | `#000000` | Page and section titles |
| text-primary | `#cbd5e1` | `#1e3a8a` | Primary body text |
| text-secondary | `#94a3b8` | `#1e3a8a` | Secondary labels, descriptions |
| text-muted | `#64748b` | `#1e3a8a` | Placeholder, metadata, timestamps |
| accent-primary | `#06b6d4` | `#1e3a8a` | Interactive elements, links, focus rings |
| accent-success | `#34d399` | `#059669` | Success states, online indicators |
| accent-warning | `#fbbf24` | `#d97706` | Warning states |
| accent-danger | `#ef4444` | `#dc2626` | Error states, destructive actions |
| border-default | `#1e293b` | `#bfdbfe` | Panel borders, card borders, dividers |
| border-subtle | `#0f172a` | `#dbeafe` | Subtle borders, disabled state |

### Prohibited

- Neon-acid colors (magenta, lime green) — they clash with the cosmic palette.
- Default browser blue (`#0000EE`) for links — always use `accent-primary`.
- Pure white (`#ffffff`) backgrounds in dark mode — always use at least `surface-card`.
- Multi-color gradients without a semantic reason (use subtle single-hue gradients only).

## Theme

ArcSpace supports two themes via `data-theme` attribute on `<html>`:

```html
<html data-theme="dark">  <!-- default -->
<html data-theme="light">
```

### Dark Theme (default)

- Deep navy/indigo backgrounds (`surface-page: #020617`).
- Cool slate text colors with white headings.
- Cyan accent for interactive elements (glow effect on hover).
- Low-contrast borders (`#1e293b`) for a clean, non-distracting layout.

### Light Theme

- Light gray-blue backgrounds (`surface-page: #f0f4f8`).
- Dark blue text and accents (`#1e3a8a` — Deep Indigo).
- White panels and elevated surfaces.
- Same semantic structure — only hex values change.

### Switch Behavior

ThemeContext toggles `data-theme` on `document.documentElement`. All components react via CSS custom properties — no imperative style changes needed.

## Typography

### Font Families

- **`font-sans`**: `Inter, system-ui, -apple-system, sans-serif` — UI text, labels, headings.
- **`font-mono`**: `JetBrains Mono, SF Mono, 'Fira Code', monospace` — Code, diagram text, data, metrics, technical content.

### Size Scale

| Name | rem | px | Usage |
|------|-----|----|-------|
| micro | 0.5625rem | 9px | Toolbar labels, timestamps, badges |
| xs | 0.6875rem | 11px | Panel headers, secondary info |
| sm | 0.75rem | 12px | Body text, form labels, buttons |
| base | 0.875rem | 14px | Primary content text |
| lg | 1rem | 16px | Subheadings |
| xl | 1.25rem | 20px | Section headings |
| 2xl | 1.5rem | 24px | Page headings |
| 3xl | 1.875rem | 30px | Hero titles |

### Color Hierarchy

| Level | Token | When to use |
|-------|-------|-------------|
| Heading | `text-heading` | H1-H3, modal titles, page titles |
| Primary | `text-primary` | Body text, table cells, form labels |
| Secondary | `text-secondary` | Descriptions, help text, non-essential info |
| Muted | `text-muted` | Placeholder text, metadata, timestamps, disabled |

### Rules

- Use `font-mono` for: code, diagram code, metrics, hours, percentages, technical IDs, keyboard shortcuts.
- Use `font-sans` for: everything else — navigation, descriptions, labels.
- Never use italic for body text.
- Never use font-size below `micro` (9px).
- Line-height: `leading-relaxed` (1.625) for paragraphs, `leading-tight` (1.25) for headings.

## Spacing & Layout

### Layout Model

The app uses a **flexbox-based column layout**:
```
┌─────────────────────────────────┐
│          Top Toolbar            │  h-7 (28px)
├─────────────────────────────────┤
│                                 │
│    Main Content Area            │  flex-1
│    (scrollable)                 │
│                                 │
└─────────────────────────────────┘
┌─────────────────────────────────┐
│          Bottom Bar             │  h-7..h-14
└─────────────────────────────────┘
```

### Spacing Tokens

| Token | Value | Tailwind | Usage |
|-------|-------|----------|-------|
| panel-x | 0.75rem | px-3 | Horizontal padding in panels/toolbars |
| panel-y | 0.5rem | py-2 | Vertical padding in panels/toolbars |
| card-padding | 1rem | p-4 | Inner padding of cards, modals |
| modal-padding | 1rem | p-4 | Inner padding of modals |
| section-gap | 1rem | gap-4 | Gap between major sections |
| element-gap | 0.5rem | gap-2 | Gap between related elements (button groups) |
| grid-gap | 0.75rem | gap-3 | Gap in grids and card lists |

### Rules

- Maximum width for modals: `max-w-lg` (32rem) or `max-w-4xl` (56rem) for presentation.
- Panels never exceed viewport height — always scrollable internally.
- Cards within a grid use equal height via `flex-col h-full`.
- Modal overlays always use `backdrop-blur-sm`.

## Components

### Button

ArcSpace does not have a reusable Button component. Buttons are inlined with consistent class patterns.

#### Primary Button

```tsx
<button className="px-3 py-1.5 text-[10px] font-mono font-bold rounded
  bg-cyan-950 border border-cyan-800 text-cyan-300
  hover:bg-cyan-900 hover:border-cyan-700 hover:text-white
  disabled:bg-elevated disabled:border-panel disabled:text-muted disabled:cursor-not-allowed
  transition-colors cursor-pointer">
  Label
</button>
```

**States:**

| State | Styles |
|-------|--------|
| Default | `bg-cyan-950 border-cyan-800 text-cyan-300` |
| Hover | `bg-cyan-900 border-cyan-700 text-white` |
| Active | `bg-cyan-800` |
| Disabled | `bg-elevated border-panel text-muted cursor-not-allowed` |
| Focus | `focus:outline-none focus:border-cyan-700` (same as hover border) |
| Loading | Add spinner icon `RefreshCw` with `animate-spin`, disable pointer |

#### Ghost / Secondary Button

```tsx
<button className="px-3 py-1.5 text-[10px] font-mono
  text-secondary hover:text-primary
  border border-panel rounded
  hover:bg-elevated
  disabled:text-muted disabled:cursor-not-allowed
  transition-colors cursor-pointer">
  Label
</button>
```

#### Danger Button

```tsx
<button className="px-3 py-1.5 text-[10px] font-mono
  bg-red-950 border border-red-800 text-red-300
  hover:bg-red-900 hover:border-red-700 hover:text-white
  transition-colors cursor-pointer">
  Label
</button>
```

#### Icon-Only Button

```tsx
<button className="w-8 h-8 rounded-full
  hover:bg-elevated border border-transparent hover:border-panel
  flex items-center justify-center
  text-secondary hover:text-heading
  transition-all cursor-pointer">
  <X className="w-4 h-4" />
</button>
```

**Rules:**
- Always use `font-mono` for button text.
- Always use `text-[10px]` for button labels (except large CTAs — use `text-xs`).
- Always include `transition-colors` and `cursor-pointer`.
- Group buttons with `gap-2` or `gap-2.5`.
- Submit buttons on the right, cancel on the left.

### Input / Textarea

No reusable component — inline patterns:

```tsx
<input className="w-full bg-input border border-panel rounded
  px-3 py-2 text-xs font-mono text-primary
  placeholder-muted
  focus:outline-none focus:border-cyan-700
  transition-colors" />
```

```tsx
<textarea className="w-full bg-input border border-panel rounded
  px-3 py-2 text-xs font-mono text-primary
  placeholder-muted resize-none
  focus:outline-none focus:border-cyan-700
  transition-colors" />
```

**Rules:**
- Always `font-mono` for technical content, `font-sans` for natural language.
- Always `resize-none` for textareas (handle overflow with scroll).
- Placeholder color: `text-muted`.
- Label above the field: `text-[10px] font-mono text-secondary uppercase tracking-wider`.

### Card

No reusable component. Pattern:

```tsx
<div className="bg-card border border-panel rounded-xl p-4">
  {/* content */}
</div>
```

**Variants:**
- Default: `bg-card border border-panel rounded-xl p-4`
- Interactive (hover): add `hover:border-cyan-800/60 hover:bg-elevated/50 transition-colors cursor-pointer`
- Selected: `bg-cyan-950 border-cyan-800/60 text-cyan-300`

### Panel

Panels are the main layout building block. They consist of:

```
┌──────────────────────────────────┐
│ Panel Header (h-7)               │  bg-panel/90 border-b border-panel px-3
│   [icon] Label    [actions]      │  text-[9px] font-mono text-secondary
├──────────────────────────────────┤
│                                  │
│ Panel Body (flex-1 overflow-y)   │  bg-page
│                                  │
└──────────────────────────────────┘
┌──────────────────────────────────┐
│ Panel Footer (optional)          │  bg-panel border-t border-panel px-3 py-2
└──────────────────────────────────┘
```

**Header pattern:**
```tsx
<div className="h-7 bg-panel/90 border-b border-panel flex items-center justify-between px-3 shrink-0">
  <div className="flex items-center gap-2">
    <Icon className="w-3 h-3 text-cyan-400" />
    <span className="text-[9px] font-mono text-secondary uppercase tracking-wider">Label</span>
  </div>
  <div className="flex items-center gap-2">
    {/* actions */}
  </div>
</div>
```

### Modal

```tsx
<div className="fixed inset-0 z-50 flex items-center justify-center
  bg-overlay backdrop-blur-sm">
  <div className="bg-panel border border-panel rounded-2xl shadow-2xl
    w-full max-w-lg max-h-[90vh] overflow-y-auto">
    
    {/* Header */}
    <div className="flex items-center justify-between p-4 border-b border-panel">
      <h2 className="text-xs font-bold text-primary font-mono">Title</h2>
      <button onClick={onClose} className="text-muted hover:text-primary cursor-pointer">
        <X className="w-4 h-4" />
      </button>
    </div>
    
    {/* Body */}
    <div className="p-4 space-y-3">
      {/* form fields or content */}
    </div>
    
    {/* Footer */}
    <div className="flex justify-end gap-2 p-4 border-t border-panel">
      <button className="px-3 py-1.5 text-[10px] font-mono text-secondary hover:text-primary
        border border-panel rounded transition-colors">Cancel</button>
      <button className="px-3 py-1.5 text-[10px] font-mono font-bold rounded
        bg-cyan-950 border border-cyan-800 text-cyan-300
        hover:bg-cyan-900 hover:border-cyan-700 hover:text-white
        transition-colors cursor-pointer">Save</button>
    </div>
  </div>
</div>
```

**Rules:**
- Z-index: modals at `z-50`, overlays at `z-40`.
- Always `max-h-[90vh] overflow-y-auto` for scroll safety.
- Header always has `border-b border-panel`.
- Footer always has `border-t border-panel` with right-aligned action buttons.
- Close button (X) is always in the header top-right.

### Badge / Pill

```tsx
<span className="text-[9px] font-mono uppercase
  bg-cyan-950 text-cyan-400 px-2 py-0.5 rounded
  border border-cyan-900/30">
  Label
</span>
```

**Color variants:**
- Cyan: `bg-cyan-950 text-cyan-400 border-cyan-900/30`
- Emerald: `bg-emerald-950 text-emerald-400 border-emerald-900/30`
- Amber: `bg-amber-950 text-amber-400 border-amber-900/30`
- Red: `bg-red-950 text-red-400 border-red-900/30`

### Select / Dropdown

```tsx
<select className="bg-elevated border border-panel rounded
  px-2 py-0.5 text-[9px] font-mono text-primary
  outline-none focus:border-cyan-800/60">
  <option value="...">Option</option>
</select>
```

### Checkbox / Toggle

```tsx
<input type="checkbox"
  className="w-2.5 h-2.5 accent-cyan-600" />
```

### Avatar / Icon Circle

```tsx
<div className="w-6 h-6 rounded-full flex items-center justify-center
  shrink-0 bg-cyan-950">
  <Icon className="w-3 h-3 text-cyan-400" />
</div>
```

User variant: `bg-elevated` with `text-secondary` icon.

## SVG Canvas

The SVG canvas renders diagram visuals (C4 PlantUML). It has its own set of tokens.

### Canvas Background

```css
var(--svg-global-bg)   /* #040817 dark, #f8fafc light */
```

Applied as `bg-[var(--svg-global-bg)]` on the canvas container.

### Node Elements

```css
--svg-node-fill: #0c1327         /* Node background */
--svg-node-stroke: #1e293b       /* Node border */
--svg-node-text: #cbd5e1         /* Node label text */
```

**Utility classes:** `.svg-node-fill`, `.svg-node-stroke`, `.svg-node-text`

**Hover effect:** Node group gets `group` class, on hover shows technology badge.

**Selection:** Selected node (matching `selectedNormId`): cyan glow ring `circle { fill: cyan-500/10; filter: blur-md; animate-pulse }`.

### Container Elements (groups)

```css
--svg-container-fill: rgba(10, 15, 37, 0.38)   /* Container background */
--svg-container-stroke: #1e293b                 /* Container border */
--svg-container-header: #1e293b                 /* Container header bar */
```

**Utility classes:** `.svg-container-fill`, `.svg-container-stroke`, `.svg-container-header`

Containers have a 24px header bar at the top with uppercase label, then the body area.

### Edge / Connection Elements

```css
--svg-edge-stroke: #1e293b      /* Connection line color */
--svg-edge-label-bg: #050b1a    /* Edge label background */
```

**Utility classes:** `.svg-edge-stroke`, `.svg-edge-label-bg`

Edges are drawn as SVG `<path>` elements with optional label `<g>` grouping a rect background and text.

### Zoom & Navigation

- Zoom range: `0.3` to `3.0` — stored in local state, applied via viewBox transform.
- Export: SVG and PNG (2x canvas resolution).
- Grid dot pattern: `16px` spacing, `var(--border-color)` dots.

## C4 Diagram Colors

C4-specific tokens for diagram element types:

| Token | Dark | Light | Element |
|-------|------|-------|---------|
| `--c4-person-stroke` | `#06b6d4` (cyan) | `#0891b2` | Person boundary |
| `--c4-person-fill` | `rgba(6,182,212,0.08)` | `rgba(8,145,178,0.06)` | Person fill |
| `--c4-container-stroke` | `#34d399` (emerald) | `#059669` | Container boundary |
| `--c4-container-fill` | `rgba(52,211,153,0.08)` | `rgba(5,150,105,0.06)` | Container fill |
| `--c4-system-stroke` | `#fbbf24` (amber) | `#d97706` | System boundary |
| `--c4-system-fill` | `rgba(251,191,36,0.08)` | `rgba(217,119,6,0.06)` | System fill |
| `--c4-database-stroke` | `#a78bfa` (violet) | `#7c3aed` | Database boundary |
| `--c4-database-fill` | `rgba(167,139,250,0.08)` | `rgba(124,58,237,0.06)` | Database fill |
| `--c4-sequence-stroke` | `#f472b6` (pink) | `#db2777` | Sequence boundary |
| `--c4-sql-table-stroke` | `#38bdf8` (sky) | `#0284c7` | SQL Table boundary |

**Light mode override:** In light theme, all C4 strokes become `#1e3a8a` (Deep Indigo) via:
```css
[data-theme="light"] {
  --c4-person-stroke: #1e3a8a;
  --c4-container-stroke: #1e3a8a;
  /* ... all others ... */
}
```

**Utility classes:** `.c4-person`, `.c4-container`, `.c4-system`, `.c4-database`, `.c4-sequence`, `.c4-sql-table`

## Animations

### Defined in CSS

| Name | Duration | Effect |
|------|----------|--------|
| `fadeIn` | 0.3s | Opacity 0→1 |
| `reverseSpin` | 4s linear infinite | 360° counter-clockwise |
| `spinForward` | 4s linear infinite | 360° clockwise |
| `orbitDot` | 12s linear infinite | Elliptical orbit (clockwise) |
| `orbitDotReverse` | 15s linear infinite | Elliptical orbit (counter-clockwise) |
| `glow-pulse` | 2s ease-in-out infinite | Opacity + box-shadow pulse |
| `glow-ring` | 2s ease-in-out infinite | Expanding ring opacity |
| `flash` | 1.8s ease-out | Full white overlay, fades out |
| `twinkle` | 2s ease-in-out infinite | Opacity oscillation (star twinkle) |
| `star-drift` | 6s ease-in-out infinite | Position drift for scattered stars |

### Usage Rules

- **Particle animations** (orbit, twinkle, star-drift) — used on Landing page and Analyzing overlay background. Managed by `useParticleAnimation` hook.
- **Loading states** — use `animate-pulse` on a small indicator dot or `animate-spin` on a `RefreshCw` icon.
- **Interactive feedback** — use `transition-colors duration-150` for hover, `transition-all duration-300` for modals/overlays.
- **Flash** — used for the 6-minute mark particle explosion event.
- Never use `animate-bounce` or `animate-ping` (too aggressive for a professional tool).

## Iconography

- **Library:** `lucide-react` — all icons come from here.
- **Naming:** Import by name: `import { X, Bot, Send } from "lucide-react"`.
- **Sizing:**
  - Micro (toolbar): `w-2.5 h-2.5`
  - Small (inline): `w-3 h-3`
  - Medium (buttons): `w-3.5 h-3.5`
  - Large (features): `w-4 h-4`
  - Hero (landing): `w-5 h-5` to `w-10 h-10`
- **Coloring:** Use Tailwind text color classes — inherits from parent or explicit `text-cyan-400`, `text-muted`, etc.
- **Icons in buttons:** Always on the left of the label with `gap-1.5` or `gap-2`.

## File Structure

```
frontend/src/
  index.css           — All CSS custom properties, animations, utility classes
  components/
    AgentPanel.tsx,
    NormativePanel.tsx,
    RiskPanel.tsx,
    PresentationModal.tsx,
    AddNormModal.tsx,
    RegenerateModal.tsx,
    DashboardPage.tsx,
    Landing.tsx,
    DiagramEditor.tsx,
    SVGCanvas.tsx,
    svg/
      SVGContainers.tsx,
      SVGEdges.tsx,
      SVGNodes.tsx
    ...
  context/
    ThemeContext.tsx   — Dark/Light theme toggle
    DiagramContext.tsx — Diagram state
    ...
```

## Adding New Design Tokens

1. Add the CSS variable to `index.css` in the appropriate `:root, [data-theme="dark"]` and `[data-theme="light"]` blocks.
2. Add a utility class with the same name if used frequently.
3. Add an entry to the YAML frontmatter of this file.
4. Document the usage rule in the relevant Markdown section.

## Migration Checklist

- [ ] Extract Button as a reusable component with variant prop (primary/ghost/danger/icon)
- [ ] Extract Input/Textarea as reusable components
- [ ] Create `frontend/src/components/ui/` directory
- [ ] Add this document as reference for all AI code generation tasks
