# Ohara Frontend Behavioral Specification (`SPEC.md`)

> **Source-of-Truth Hierarchy**
> 1. **Frozen Logic & API Contracts** (`src/api/*`, `src/stores/*`, `src/composables/*`, `src/utils/*`, `src/types/api.ts`) — absolute law for data flow, endpoints, and state.
> 2. **This File (`docs/SPEC.md`)** — absolute law for routes, auth/role guards, user journeys, and edge states.
> 3. **`docs/DESIGN.md`** — absolute law for visual tokens, typography, spacing, layout shell, and component ergonomics.

---

## 1. Architecture & Frozen Boundaries

- **Framework:** Vue 3 (`<script setup lang="ts">`), Vue Router 5, Pinia 3, Tailwind CSS v4, Vite 8.
- **Embed Target:** `npm run build:embed` outputs to `src/backend/ui/dist` for the Go single binary.
- **Frozen Active Modules (DO NOT alter behavior or endpoint contracts):**
  - `src/api/{client,manga,folder,lan,localBridge,devices,preferences,upload,logs}.ts`
  - `src/stores/{auth,manga,folder,upload,preferences,devices}.ts`
  - `src/composables/{useLibraryView,useLibrarySlugs,useReaderSetup,usePageNavigation,useReaderPageLoading,useReaderScrollPages,useChapterScroll,useTouchGestures,useZoomAndPan,useDesktopReaderZoom,useTheme}.ts`
  - `src/utils/{mangaMetadata,folderCovers,naturalSort,uploadFiles,uploadStorage,userPfp}.ts`
- **Rebuilt UI Layer:** `index.html`, `src/main.ts`, `src/App.vue`, `src/assets/main.css`, `src/components/**`, `src/views/**`.
- **Dead Legacy Code to Remove (29 orphaned files + unused CSS):**
  - Views: `src/views/VideoView.vue`
  - Components: `ImportCard.vue`, `LogsTable.vue`, `MediaCard.vue`, `OperationsCard.vue`, `TelemetryCard.vue`, `components/media/*` (5 files), `components/uploads/{DropZone,SystemInput,SystemParameters,SystemToggle}.vue`
  - Stores: `stores/{audio,player,video}.ts`
  - APIs: `api/{audio,video,deployments}.ts`
  - Composables & Utils: `composables/useLibraryFormatting.ts`, `utils/debounce.ts`
  - Assets: `assets/audio-cover/audio-cover-{1..6}.png`
  - Imports: remove unused `import 'primeicons/primeicons.css'` from `src/main.ts` and unused `Material Symbols Outlined` font link from `index.html`.

---

## 2. Entry Points & Routing Guards

### Dual Entry Mount (`src/main.ts`)
1. Always calls `initializeTheme()` before mount.
2. **Standalone Companion Setup Mode:** If `location.hostname === '127.0.0.1'` and `/^\/setup\/[a-f0-9]{48}\/$/.test(location.pathname)`, dynamically imports and mounts `views/LANSetupView.vue` directly to `#root` (no Pinia, no Vue Router).
3. **Standard App Mode:** Mounts `App.vue` with Pinia + Vue Router and cleans up `?__ohara_reload` / `sessionStorage['ohara:stale-bundle-reload']` on `router.isReady()`.

### Routes (`src/router/index.ts`)
| Path | View / Redirect | Guard / Meta |
| :--- | :--- | :--- |
| `/` | `HomeView.vue` | Auth required |
| `/library` | `LibraryView.vue` | Auth required; `?folder=<id\|slug>` |
| `/reader` | `ReaderView.vue` | Auth required; `?manga=<id>&page=<0-based>&total=<count>`; remounts on `route.query.manga` |
| `/lan/read/:fingerprint([a-f0-9]{64})` (`lan-resume`) | `LANResumeView.vue` | Auth required + `user.lan === true` |
| `/settings` | `SettingsView.vue` | Auth required; supports `#pc-library` anchor |
| `/logs` | `LogsView.vue` | `requiresAdmin: true` |
| `/admin/approvals` | `AdminView.vue` | `requiresAdmin: true` |
| `/network` | Redirect → `/settings` | `requiresAdmin: true` |
| `/login` | `LoginView.vue` | `fullscreen: true, public: true`; `?local=1`, `?chapter=<64-hex>` |
| `/register` | `RegisterView.vue` | `fullscreen: true, public: true` |

### App Shell Invariants (`App.vue`)
- Initializes `uploadStore.initialize(authStore.user?.lan ? null : (authStore.user?.id ?? null))` reactively.
- Switches `<meta name="viewport">` to zoomable (`maximum-scale=5.0, user-scalable=yes`) on `/reader` and locked elsewhere.
- Keys `<RouterView>` on `route.path === '/reader' ? String(route.query.manga) : undefined`.
- Connects device SSE stream (`deviceStore.connectEvents()`) and loads devices silently when `!authStore.user?.lan`.
- Fullscreen routes (`/login`, `/register`) render without navigation chrome. `/reader` renders edge-to-edge without persistent sidebar/bottom-bar chrome obstructing pages.

---

## 3. View-by-View Behavioral Contracts

### 3.1 Home (`HomeView.vue` — `/`)
- Loads `fetchMangaLibrary()` and (if `!auth.user?.lan`) `fetchLANHistory()`; deduplicates LAN items by `fingerprint`.
- Filters to `pageCount > 0 && !hiddenFromHome && valid Date.parse(updatedAt)`, sorted descending by `updatedAt` (tie-break `b.id - a.id`), capped at 24.
- **Hero ("Continue Reading"):** Index `0`. Readable items open `/reader`; offline items (`online === false`) show offline badge + link to `/settings#pc-library`; LAN-only entries (`lanFingerprint`) show "On your PC" with remove button; online remote device items show device badge and open `/reader`.
- **Recent Grid:** Indices `1..23`. Shows cover (with icon fallback on image error), title, progress (`page / total` + progress bar + "Completed" badge when on last page), device/offline status, and per-item **Remove from Home** (`hideLANHistory` or `hideMangaFromHome`) with error banner if removal fails.
- **States:** `loading`, `error` (with Retry), `empty` ("Open library" CTA).

### 3.2 Library (`LibraryView.vue` — `/library`)
- Powered by `useLibraryView()`. Preserves folder navigation (`?folder=<id|slug>`), breadcrumbs back to root `Library`, natural sorting, search input (`"Search this folder…"`), and source filter pills (`All`, `Server`, per-device with online indicator + count, plus link to `/settings#pc-library`) when `!localLibrary && devices.length > 0`.
- **Folders (`FolderCard.vue`):** Cover chosen via `selectFolderCoverChapters`, status badge (`Offline`, `Latest read`, or device `sourceLabel`), click opens folder. When `!readOnly` (`!localLibrary && folder.id >= 0`), exposes `ActionMenu` with `Rename`, `Move`, `Delete`.
- **Chapters (`VaultCard.vue`):** Cover (`getMangaCoverUrl`), title (`mangaTitle`), subtitle (`mangaSubtitle`), page progress (`currentPage / pageCount`), offline/device indicator, optional release metadata popover/details (filename, sources, group, language without triggering card click). Click opens `/reader` or displays dismissible offline notice with link to `/settings#pc-library`. When `!readOnly` (`!localLibrary && manga.id >= 0`), exposes `ActionMenu` with `Move`, `Delete`.
- **Actions (hidden in LAN mode):**
  - `New folder` (hidden when `readOnly`), `Upload files` (`selectUploadFiles` + hidden `.cbz` file input), `Transfers` drawer trigger with active/queued badge count.
  - **Upload Confirmation Dialog:** Lists `draftItems` (with "Already exists" tag) and `rejectedItems`; `Cancel/Clear` calls `clearQueue()`, `Upload` calls `processAll()` and opens `LibraryTransfersPanel`.
  - **New Folder / Rename Folder Dialogs:** Auto-focus input, submit creates/updates folder.
  - **Delete Confirmation Dialog:** Works for folders (warns recursive delete, disk files untouched) and manga archives.
  - **Move Dialog (`LibraryMoveDialog.vue`):** Excludes self/descendants and current parent, lists root `Library` + folders with collapsible breadcrumbs.
  - **Transfers Drawer (`LibraryTransfersPanel.vue` + `TransferItem.vue`):** Resume interrupted transfers banner (`reselectTransfers`), pause/resume/retry/reorder/cancel per transfer, total bandwidth + queue count footer.
- **Keyboard:** `Escape` closes open dialogs/drawers; `ActionMenu` supports Arrow/Home/End/Tab/Escape.
- **Edge States:** Loading, store errors, action errors, filtered-empty ("Show all sources" reset), LAN empty, normal empty (Upload + Connect device CTAs).

### 3.3 Reader (`ReaderView.vue` — `/reader`)
- Preserves all frozen composables: `useReaderSetup`, `usePageNavigation`, `useReaderPageLoading`, `useReaderScrollPages`, `useChapterScroll`, `useTouchGestures`, `useZoomAndPan`, `useDesktopReaderZoom`, plus `probeLocalBridge` / `fetchMangaPageResponse`.
- **Reading Modes:** Paged/swipe (`!scrollReadingForManga`) and Vertical Scroll (`scrollReadingForManga`), plus LTR/RTL (`rightToLeftSwipeForManga`).
- **Interactions Preserved:**
  - Mobile paged: horizontal swipe, 16px edge guard, single tap toggles HUD chrome, double tap `2.25x` zoom, pinch `1x–4x`, momentum pan.
  - Desktop paged: click-to-zoom (`2.25x` cursor-tracked), wheel paging with momentum debounce, `ArrowLeft`/`a` and `ArrowRight`/`d`.
  - Scroll mode: windowed prefetch, IntersectionObserver + settle page sync, desktop click-to-zoom + 20% edge auto-scroll, overscroll chapter jump toast + progress bar.
  - Progress synced via `router.replace` and 500ms debounced `updateProgress` (flushed on unmount).
- **Clean HUD Upgrade:** Auto-hiding minimal top bar (Back to Library, chapter title, chapter prev/next, quick reading-mode popover wired to `usePreferencesStore` for Scroll & RTL toggles, and theme toggle) + minimal bottom page bar (`currentPage + 1 / totalPages`, source badge `Local` / device name, prev/next page buttons on desktop).
- **Offline State:** Clear centered offline screen with `Retry connection`, `Back to library`, and `Check devices`.

### 3.4 Auth (`LoginView.vue`, `RegisterView.vue`) & Account (`UserModal.vue`)
- **Login (`/login`):** Standard mode + Local/LAN mode (`?local=1` or `?chapter=<64-hex>`, pre-fills `reader`, hides register link). Shows post-registration notice (`history.state.justRegistered`) and 403 `Account pending approval` info banner. Redirects accurately to `lan-resume`, `/library`, or `/`.
- **Register (`/register`):** Username + password → `authStore.register` → `/login` with `state: { justRegistered: true }`.
- **Account Modal (`UserModal.vue`):** Avatar picker (`USER_PFP_OPTIONS` → `updatePFP`), password change form (hidden in LAN mode → `changePassword`), logout (`authStore.logout` → `/login`), `Escape` closes cleanly.

### 3.5 Settings (`SettingsView.vue` — `/settings`) & Companion (`LANSetupPanel.vue`, `LANSetupView.vue`)
- Organized into clean sections without overwhelming clutter:
  1. **Reading Preferences:** `Scroll reading` toggle and `Right-to-left swipe` toggle (disabled when scroll is enabled) wired to `usePreferencesStore`.
  2. **Appearance:** Dark / Light theme toggle wired to `useTheme()`.
  3. **Connected Devices (`#pc-library`, hidden in LAN mode with LAN hint instead):**
     - Device list with online/offline status, chapter count, last seen, inline rename, inline delete confirmation, refresh button.
     - One-click **Windows Companion** (`Connect this PC` → `ohara-lan://setup` + opens `<dialog>` with `<LANSetupPanel website />`; `Download for Windows` → `/downloads/ohara-lan.exe`).
     - Collapsible **Manual CLI / Headless Device** token generator (`POST /api/devices`) with copyable `.env` & `ohara sync` command.
     - Collapsible **Legacy LAN Sync Token** generate/revoke (`createLANToken` / `revokeLANToken`).
- **`LANSetupPanel.vue` & `LANSetupView.vue`:** Preserves both standalone (`./` endpoints) and website modal (`http://127.0.0.1:8786/bridge/`) modes, scan progress/ETA polling, folder picker, autostart toggle, auth re-register recovery, and collapsible direct LAN IP panel.

### 3.6 LAN Resume (`LANResumeView.vue`), Admin (`AdminView.vue`), Logs (`LogsView.vue`)
- **LAN Resume:** Calls `fetchLANChapter(fingerprint, signal)` → redirects to `/reader` or shows clear 404/error state with link to `/library`.
- **Admin Approvals (`/admin/approvals`):** Lists pending users (`GET /api/admin/users/pending`), inline approve/reject with per-user loading lock and inline error banner (no `window.alert`).
- **System Logs (`/logs`):** Live SSE stream (`createLogStream`), auto-scroll, level color-coding (`INFO`, `WARN`, `ERR`, `SYS`), Pause/Resume, Clear, Export CSV.
