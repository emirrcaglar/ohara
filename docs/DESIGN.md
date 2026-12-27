# Ohara Frontend Design System (`DESIGN.md`)

> **Design North Star:** *Industrial Hardware Press* — a deliberate fusion of **Precision Hardware (Teenage Engineering / Braun)** and **Brutalist Manga Press (Tokyo Print Archive)**. Crisp `2px` milled corners, subtle dot-matrix canvas, heavy `Space Grotesk` display typography, `JetBrains Mono` index stamps, 12-segment mechanical progress gauges, hard offset shadows on key focal blocks, and high-vis signal orange (`#ff5500`) used with surgical restraint.

---

## 1. Visual Identity & Color System

- **Theme Modes:** Dark + Light toggle (`html[data-theme='dark' | 'light']`), **Dark default**, persisted via `localStorage['ohara:theme']`.
- **Canvas Texture:** Subtle `16px` dot-matrix grid on app backgrounds (never on the Reader canvas, which stays pure distraction-free matte ink).
- **Single Signal Accent:** Industrial safety orange-vermilion (`#ff5500` dark / `#e04600` light) + phosphor green (`#22c55e`) strictly for live/online hardware LED dots.

### Semantic Tokens (`src/assets/main.css`)

| Token | Dark (`default`) | Light | Usage |
| :--- | :--- | :--- | :--- |
| `--bg` | `#080808` | `#eceae3` | Pure obsidian / archival paper canvas |
| `--surface` | `#101010` | `#f7f6f1` | Cards, panels, rail, modals |
| `--surface-elevated` | `#171717` | `#e4e1d8` | Inputs, control wells, hover surfaces |
| `--surface-subtle` | `#202020` | `#d8d5ca` | Inactive segments, subtle fills |
| `--border` | `#242424` | `#c8c4b8` | Standard structural `1px` lines |
| `--border-strong` | `#3d3d3d` | `#18181b` | Heavy `2px` rule dividers, focal frames |
| `--fg` | `#f3f3f0` | `#141416` | High-contrast primary ink |
| `--fg-muted` | `#949494` | `#55555c` | Secondary copy & metadata |
| `--fg-subtle` | `#636363` | `#7d7c76` | Quiet captions, index stamps |
| `--accent` | `#ff5500` | `#e04600` | Primary CTA, active nav, gauge fill |
| `--accent-hover` | `#ff6b1f` | `#c43b00` | Primary hover |
| `--accent-fg` | `#0e0c0a` | `#ffffff` | Ink on accent |
| `--accent-soft` | `rgba(255, 85, 0, 0.14)` | `rgba(224, 70, 0, 0.11)` | Subtle active tint |
| `--press-shadow` | `#ff5500` | `#141416` | Hard offset print shadow (`3px 3px 0` / `4px 4px 0`) |
| `--danger` | `#ef4444` | `#c81e1e` | Destructive actions |
| `--success` | `#22c55e` | `#16803c` | Hardware LED online/live indicator |

---

## 2. Typography & Tone

- **Display Font:** `'Space Grotesk'` (`600` / `700`, tight tracking) for headings, brand mark, and focal titles.
- **Technical Mono Font:** `'JetBrains Mono'` for index stamps (`01 // CONTINUE`, `02 // LIBRARY`), page counters (`P.12 / 24`), status chips (`LIVE`, `OFFLINE`), and mechanical labels.
- **Body Font:** `'Inter'` for clean multi-line descriptions and settings copy.

---

## 3. Signature Tactile Patterns

- **Corners:** `2px` (`rounded-[2px]`) across all buttons, cards, inputs, switches, badges, and dialogs.
- **Hard Offset Shadows:** `.press-card` (`box-shadow: 4px 4px 0 var(--press-shadow)`) on focal Hero / Auth / Modal containers; `.btn-primary` tactile press (`box-shadow: 2px 2px 0 var(--border-strong)`, depressing `translate(1px, 1px)` on click).
- **Heavy Rule Dividers:** `border-b-2 border-line-strong` under major page headers.
- **Mechanical Segmented Gauges:** 12-segment hardware progress bar on Continue Reading hero; crisp `3px` progress track on grid covers.
- **Mechanical Switches:** Crisp rectangular `2px` tracks with tactile square thumbs and `[ ON ] / [ OFF ]` mono readouts where appropriate.
- **Reader Canvas:** Pure distraction-free `#09090a` / `#eceae3` with zero dot-grid noise; auto-hiding sharp `2px` industrial HUD pill with mono readouts and quick mode toggles.
