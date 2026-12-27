# Ohara Frontend Redo Task Checklist (`REDO_TASKS.md`)

Execution order is strictly **bottom-up** with deterministic checks (`type-check`, `playwright`, `build:embed`, `go build`) gating each stage.

## Stage 1: Baseline & Verification Harness
- [x] Install `@playwright/test` and Chromium browser in `src/frontend`.
- [x] Add `playwright.config.ts` and semantic behavioral E2E suite in `src/frontend/e2e/ohara.spec.ts`.
- [x] Run baseline verification against the original app (10/10 passing).

## Stage 2: Cleanup Dead Legacy Code & Design Foundation
- [x] Remove the 29 orphaned legacy files (`VideoView.vue`, dead dashboard/media/upload components, dead audio/video/deployments stores/APIs/assets/utils) and unused `primeicons` import.
- [x] Update `index.html` (`Inter` + `JetBrains Mono`, remove `Material Symbols Outlined` & `Space Grotesk`, clean title `Ohara`).
- [x] Rewrite `src/assets/main.css` with monochrome + subtle warm amber tokens (dark/light), refined `4–6px` controls/surfaces, and clean scrollbar.

## Stage 3: Primitives & Responsive Hybrid App Shell
- [x] Rebuild `src/components/ui/ActionMenu.vue` (refined popover, keyboard accessible, Lucide icons).
- [x] Rebuild `src/components/Sidebar.vue` (desktop collapsible rail with persisted state), `TopBar.vue` (minimal mobile header), and `BottomNav.vue` (mobile bottom tab bar).
- [x] Rebuild `src/components/UserModal.vue` (clean centered account/avatar/password/logout dialog).
- [x] Update `src/App.vue` (fullscreen reader & auth handling, desktop rail layout, mobile header + bottom tab bar, route-ready mount guard).

## Stage 4: Core Views Rebuild
- [x] Rebuild `LoginView.vue` & `RegisterView.vue` (minimal auth cards, LAN `?local=1`/`?chapter=` support).
- [x] Rebuild `HomeView.vue` (clean Continue Reading hero + Recent `2:3` cover grid).
- [x] Rebuild `LibraryView.vue` + `VaultHeader.vue`, `FolderCard.vue`, `VaultCard.vue`, `LibraryMoveDialog.vue`, `LibraryTransfersPanel.vue`, `TransferItem.vue` (toolbar actions replacing overlapping FABs, crisp `2:3` cover grid).
- [x] Rebuild `ReaderView.vue` (full-bleed distraction-free canvas, auto-hiding top/bottom HUD, in-reader quick Scroll/RTL/Theme popover, all frozen gestures & zoom intact).

## Stage 5: Secondary Views Rebuild
- [x] Rebuild `SettingsView.vue` (calm stacked sections for Appearance, Reading, Connected Devices, collapsible CLI/LAN token panels).
- [x] Rebuild `LANSetupPanel.vue`, `LANSetupView.vue`, and `LANResumeView.vue`.
- [x] Rebuild `AdminView.vue` (inline error handling, clean pending approvals list) and `LogsView.vue` (crisp mono log stream).

## Stage 6: Automated Visual & Functional Evaluation Loop
- [x] Run Playwright E2E behavioral suite + capture Desktop (`1280x800`) and Mobile (`390x844`) screenshots (Dark + Light).
- [x] Run skeptical Evaluator visual audit against `docs/SPEC.md` and `docs/DESIGN.md` and apply polish fixes (shell flash guard, offline cover ghost icon removal, tighter mobile Home header).
- [x] Verify `npm run type-check`, `npx playwright test`, `npm run build:embed`, and Go backend compilation.
