<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  ArrowUpRight,
  Download,
  FolderOpen,
  FolderPlus,
  Link2,
  Loader2,
  Power,
  RefreshCw,
  Terminal,
  Trash2,
  Unlink,
} from 'lucide-vue-next'

interface ScanProgress {
  phase: string
  total: number
  scanned: number
  skipped?: number
  current?: string
}

interface PairingView {
  code: string
  url: string
}

interface LogEntry {
  time: string
  level: string
  message: string
}

interface CompanionState {
  server: string
  deviceName: string
  paired: boolean
  folders: string[]
  connected: boolean
  scanning: boolean
  scan?: ScanProgress
  chapters: number
  syncError: string
  autoStart: boolean
  updateAvailable: boolean
  updating: boolean
  pairing?: PairingView
  logs: LogEntry[]
}

interface CompanionBridge {
  GetState(): Promise<CompanionState>
  StartPairing(server: string, deviceName: string): Promise<PairingView>
  CancelPairing(): Promise<void>
  OpenPairingURL(): Promise<void>
  Unpair(): Promise<void>
  AddFolder(): Promise<string[]>
  RemoveFolder(folder: string): Promise<string[]>
  RescanNow(): Promise<void>
  SetAutoStart(enabled: boolean): Promise<void>
  OpenWebLibrary(): Promise<void>
  CheckForUpdate(): Promise<boolean>
  InstallUpdate(): Promise<void>
  QuitApp(): Promise<void>
}

interface WailsRuntime {
  EventsOn(eventName: string, callback: (data: CompanionState) => void): () => void
}

declare global {
  interface Window {
    go?: { main?: { App?: CompanionBridge } }
    runtime?: WailsRuntime
  }
}

const app = () => window.go?.main?.App

const state = ref<CompanionState>({
  server: '',
  deviceName: 'My PC',
  paired: false,
  folders: [],
  connected: false,
  scanning: false,
  chapters: 0,
  syncError: '',
  autoStart: false,
  updateAvailable: false,
  updating: false,
  logs: [],
})

const serverInput = ref('')
const deviceNameInput = ref('')
const actionError = ref('')
const busy = ref(false)
const showLogs = ref(false)
let stopEvents: (() => void) | undefined

const serverHost = computed(() => {
  if (!state.value.server) return 'Not configured'
  try {
    return new URL(state.value.server).host
  } catch {
    return state.value.server
  }
})

const scanPercent = computed(() => {
  const s = state.value.scan
  if (!s || s.total <= 0) return null
  return Math.min(100, Math.round((s.scanned / s.total) * 100))
})

const recentLogs = computed(() => [...state.value.logs].reverse().slice(0, 30))

function applyState(next: CompanionState) {
  const firstLoad = !serverInput.value && next.server
  const firstName = !deviceNameInput.value && next.deviceName
  state.value = next
  if (firstLoad) serverInput.value = next.server
  if (firstName) deviceNameInput.value = next.deviceName
}

async function runAction(fn: () => Promise<unknown>) {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  try {
    await fn()
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

async function startPairing() {
  await runAction(async () => {
    await app()?.StartPairing(serverInput.value, deviceNameInput.value)
  })
}

async function cancelPairing() {
  await runAction(async () => {
    await app()?.CancelPairing()
  })
}

async function openPairingURL() {
  await app()?.OpenPairingURL()
}

async function unpair() {
  await runAction(async () => {
    await app()?.Unpair()
  })
}

async function addFolder() {
  await runAction(async () => {
    await app()?.AddFolder()
  })
}

async function removeFolder(folder: string) {
  await runAction(async () => {
    await app()?.RemoveFolder(folder)
  })
}

async function rescan() {
  await app()?.RescanNow()
}

async function toggleAutoStart() {
  await runAction(async () => {
    await app()?.SetAutoStart(!state.value.autoStart)
  })
}

async function openLibrary() {
  await app()?.OpenWebLibrary()
}

async function installUpdate() {
  await runAction(async () => {
    await app()?.InstallUpdate()
  })
}

async function quit() {
  await app()?.QuitApp()
}

onMounted(async () => {
  if (window.runtime?.EventsOn) {
    stopEvents = window.runtime.EventsOn('state', applyState)
  }
  const initial = await app()?.GetState()
  if (initial) {
    applyState(initial)
    if (initial.server) serverInput.value = initial.server
    if (initial.deviceName) deviceNameInput.value = initial.deviceName
  }
})

onBeforeUnmount(() => {
  stopEvents?.()
})
</script>

<template>
  <div class="dot-canvas flex h-dvh flex-col overflow-hidden bg-canvas text-fg">
    <!-- Top Header -->
    <header class="flex shrink-0 items-center justify-between gap-3 border-b-2 border-line-strong bg-surface px-4 py-3">
      <div class="flex min-w-0 items-center gap-2.5">
        <img
          src="/favicon.ico"
          alt="Ohara"
          class="h-7 w-7 shrink-0 rounded-[2px] border border-line-strong bg-canvas object-contain p-0.5"
        />
        <div class="min-w-0">
          <h1 class="truncate font-display text-sm font-bold uppercase tracking-tight leading-none text-fg">
            Ohara Companion
          </h1>
          <p class="mt-0.5 truncate font-mono text-[10px] uppercase tracking-wider text-fg-subtle">
            {{ state.paired ? serverHost : 'Desktop Sync Daemon' }}
          </p>
        </div>
      </div>

      <span
        class="inline-flex shrink-0 items-center gap-1.5 rounded-[2px] border border-line-strong bg-elevated px-2 py-1 font-mono text-[10px] font-bold uppercase tracking-wider"
        :class="state.connected ? 'text-fg' : 'text-fg-muted'"
      >
        <span
          class="h-2 w-2 rounded-full"
          :class="
            state.connected
              ? 'led-online'
              : state.paired || state.pairing
                ? 'led-accent animate-pulse'
                : 'bg-fg-subtle'
          "
        />
        <span>
          {{
            state.connected
              ? 'LIVE'
              : state.pairing
                ? 'PAIRING'
                : state.paired
                  ? 'OFFLINE'
                  : 'SETUP'
          }}
        </span>
      </span>
    </header>

    <!-- Scrollable Body -->
    <main class="min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
      <!-- Auto-Update Banner -->
      <div
        v-if="state.updateAvailable"
        class="press-frame flex items-center justify-between gap-3 border-l-4 border-l-accent p-3"
      >
        <div class="min-w-0">
          <p class="section-stamp text-accent">Update Ready</p>
          <p class="mt-0.5 text-xs text-fg">A newer companion binary is available on your server.</p>
        </div>
        <button type="button" class="btn-primary shrink-0 px-3 py-1.5 text-[11px]" :disabled="state.updating || busy" @click="installUpdate">
          <Loader2 v-if="state.updating" class="h-3.5 w-3.5 animate-spin" />
          <Download v-else class="h-3.5 w-3.5" />
          <span>{{ state.updating ? 'Updating…' : 'Install' }}</span>
        </button>
      </div>

      <!-- Error Alert -->
      <p
        v-if="actionError || state.syncError"
        role="alert"
        class="rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
      >
        {{ actionError || state.syncError }}
      </p>

      <!-- Pairing / Connection Deck -->
      <section v-if="state.pairing" class="press-frame space-y-4 p-4">
        <div>
          <p class="section-stamp text-accent">Browser Approval</p>
          <h2 class="mt-0.5 font-display text-base font-bold uppercase text-fg">
            Approve this PC in Ohara
          </h2>
          <p class="mt-1 text-xs leading-relaxed text-fg-muted">
            Your browser should open automatically. Verify the code below and click
            <strong class="text-fg">Approve device</strong>.
          </p>
        </div>

        <div class="rounded-[2px] border-2 border-line-strong bg-elevated px-4 py-3 text-center">
          <p class="font-mono text-2xl font-bold tracking-[0.22em] text-accent">
            {{ state.pairing.code }}
          </p>
          <p class="mt-1.5 flex items-center justify-center gap-1.5 font-mono text-[10px] uppercase text-fg-muted">
            <Loader2 class="h-3 w-3 animate-spin text-accent" />
            <span>Waiting for approval…</span>
          </p>
        </div>

        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-secondary flex-1" @click="openPairingURL">
            <ArrowUpRight class="h-3.5 w-3.5" />
            <span>Open browser</span>
          </button>
          <button type="button" class="btn-ghost" :disabled="busy" @click="cancelPairing">
            Cancel
          </button>
        </div>
      </section>

      <section v-else-if="!state.paired" class="press-frame space-y-4 p-4">
        <div>
          <p class="section-stamp text-accent">Connect Server</p>
          <h2 class="mt-0.5 font-display text-base font-bold uppercase text-fg">
            Pair with your Ohara server
          </h2>
          <p class="mt-1 text-xs leading-relaxed text-fg-muted">
            Stream local CBZ folders to your library without copying files.
          </p>
        </div>

        <form class="space-y-3" @submit.prevent="startPairing">
          <div class="space-y-1">
            <label for="server-url" class="section-stamp block">Ohara server URL</label>
            <input
              id="server-url"
              v-model="serverInput"
              type="text"
              required
              placeholder="https://ohara.example.com"
              class="input-field font-mono text-xs"
            />
          </div>

          <div class="space-y-1">
            <label for="device-name" class="section-stamp block">Device name</label>
            <input
              id="device-name"
              v-model="deviceNameInput"
              type="text"
              maxlength="80"
              placeholder="Gaming PC"
              class="input-field font-mono text-xs"
            />
          </div>

          <button type="submit" class="btn-primary w-full" :disabled="busy || !serverInput.trim()">
            <Loader2 v-if="busy" class="h-3.5 w-3.5 animate-spin" />
            <Link2 v-else class="h-3.5 w-3.5" />
            <span>Pair via browser</span>
          </button>
        </form>
      </section>

      <section v-else class="press-frame space-y-3.5 p-4">
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <p class="section-stamp">Connected Device</p>
            <h2 class="mt-0.5 truncate font-display text-base font-bold uppercase text-fg">
              {{ state.deviceName }}
            </h2>
          </div>
          <div class="text-right font-mono tabular-nums">
            <p class="text-lg font-bold leading-none text-accent">{{ state.chapters.toLocaleString() }}</p>
            <p class="mt-0.5 text-[10px] uppercase text-fg-subtle">Chapters</p>
          </div>
        </div>

        <!-- Live scan progress -->
        <div v-if="state.scanning" class="space-y-1.5 rounded-[2px] border border-line bg-elevated p-2.5">
          <div class="flex items-center justify-between gap-2 font-mono text-[10px] font-bold uppercase">
            <span class="flex items-center gap-1.5 text-fg">
              <Loader2 class="h-3 w-3 animate-spin text-accent" />
              <span>{{ state.scan?.phase || 'Scanning' }}</span>
            </span>
            <span v-if="scanPercent !== null" class="text-accent tabular-nums">{{ scanPercent }}%</span>
          </div>
          <div class="h-1.5 w-full overflow-hidden rounded-[1px] bg-subtle">
            <div
              class="h-full bg-accent transition-[width] duration-200"
              :style="{ width: `${scanPercent ?? 35}%` }"
            />
          </div>
          <p v-if="state.scan?.current" class="truncate font-mono text-[10px] text-fg-muted">
            {{ state.scan.current }}
          </p>
        </div>

        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-primary flex-1" @click="openLibrary">
            <span>Open library</span>
            <ArrowUpRight class="h-3.5 w-3.5" />
          </button>
          <button type="button" class="btn-secondary" :disabled="state.scanning" @click="rescan">
            <RefreshCw class="h-3.5 w-3.5" :class="state.scanning ? 'animate-spin' : ''" />
            <span>Rescan</span>
          </button>
          <button type="button" class="btn-icon h-9 w-9 hover:text-danger" title="Disconnect & unpair" aria-label="Unpair device" @click="unpair">
            <Unlink class="h-4 w-4" />
          </button>
        </div>
      </section>

      <!-- Shared Folders -->
      <section class="press-card space-y-3 p-4">
        <div class="flex items-center justify-between gap-2 border-b border-line pb-2.5">
          <div>
            <p class="section-stamp text-fg">Shared Folders</p>
            <p class="mt-0.5 font-mono text-[10px] text-fg-subtle">
              {{ state.folders.length }} {{ state.folders.length === 1 ? 'FOLDER' : 'FOLDERS' }} WATCHED
            </p>
          </div>
          <button type="button" class="btn-secondary px-2.5 py-1.5 text-[11px]" :disabled="busy" @click="addFolder">
            <FolderPlus class="h-3.5 w-3.5" />
            <span>Add folder</span>
          </button>
        </div>

        <ul v-if="state.folders.length > 0" class="divide-y divide-line">
          <li
            v-for="folder in state.folders"
            :key="folder"
            class="flex items-center justify-between gap-2 py-2 first:pt-0 last:pb-0"
          >
            <div class="flex min-w-0 items-center gap-2">
              <FolderOpen class="h-3.5 w-3.5 shrink-0 text-accent" />
              <span class="truncate font-mono text-xs text-fg" :title="folder">{{ folder }}</span>
            </div>
            <button
              type="button"
              class="btn-icon h-7 w-7 shrink-0 hover:text-danger"
              aria-label="Remove folder"
              title="Remove folder"
              :disabled="busy"
              @click="removeFolder(folder)"
            >
              <Trash2 class="h-3.5 w-3.5" />
            </button>
          </li>
        </ul>
        <p v-else class="py-3 text-center font-mono text-xs text-fg-muted">
          No folders added yet. Click <strong class="text-fg">Add folder</strong> to share CBZ archives.
        </p>
      </section>

      <!-- System Settings & Logs -->
      <section class="press-card divide-y divide-line">
        <button
          type="button"
          role="switch"
          :aria-checked="state.autoStart"
          :disabled="busy"
          class="focus-ring flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors hover:bg-elevated/50"
          @click="toggleAutoStart"
        >
          <div>
            <p class="font-display text-xs font-bold uppercase text-fg">Start with Windows</p>
            <p class="mt-0.5 text-[11px] text-fg-muted">Launch quietly in the system tray on sign-in.</p>
          </div>
          <span class="hw-switch" :data-on="state.autoStart">
            <span class="hw-switch-thumb" />
          </span>
        </button>

        <div>
          <button
            type="button"
            class="focus-ring flex w-full items-center justify-between gap-2 px-4 py-3 text-left font-mono text-[11px] font-bold uppercase tracking-wider text-fg hover:bg-elevated/50"
            @click="showLogs = !showLogs"
          >
            <span class="flex items-center gap-2">
              <Terminal class="h-3.5 w-3.5 text-accent" />
              <span>Activity Log</span>
            </span>
            <span class="text-[10px] text-fg-subtle tabular-nums">{{ recentLogs.length }}</span>
          </button>

          <div
            v-if="showLogs"
            class="max-h-40 space-y-1 overflow-y-auto border-t border-line bg-canvas/70 px-3 py-2 font-mono text-[10px]"
          >
            <p v-if="recentLogs.length === 0" class="text-fg-subtle">No activity yet.</p>
            <div v-for="(entry, idx) in recentLogs" :key="idx" class="flex gap-2 leading-snug">
              <span class="shrink-0 text-fg-subtle tabular-nums">{{ entry.time.slice(11, 19) }}</span>
              <span
                class="min-w-0 break-words"
                :class="
                  entry.level === 'ERR'
                    ? 'text-danger'
                    : entry.level === 'WARN'
                      ? 'text-accent'
                      : 'text-fg-muted'
                "
              >
                {{ entry.message }}
              </span>
            </div>
          </div>
        </div>
      </section>
    </main>

    <!-- Footer -->
    <footer class="flex shrink-0 items-center justify-between gap-2 border-t border-line bg-surface px-4 py-2 font-mono text-[10px] text-fg-subtle">
      <span>Closing hides to tray</span>
      <button type="button" class="inline-flex items-center gap-1 uppercase text-fg-muted hover:text-danger" @click="quit">
        <Power class="h-3 w-3" />
        <span>Quit</span>
      </button>
    </footer>
  </div>
</template>
