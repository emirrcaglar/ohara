<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  ChevronDown,
  Copy,
  Download,
  FolderOpen,
  LoaderCircle,
  Play,
  RefreshCw,
  Square,
  Wifi,
} from 'lucide-vue-next'
import { lanBridge, lanBridgeHeaders } from '../api/lan'
import { createDevice } from '../api/devices'

interface ScanProgress {
  phase: 'discovering' | 'indexing' | 'saving' | string
  total: number
  scanned: number
  skipped?: number
  current?: string
}

interface SetupDetails {
  folder: string
  server: string
  deviceName: string
  defaultDeviceName: string
  enableLAN: boolean
  autoStart: boolean
  running: boolean
  connected: boolean
  chapters: number
  syncError: string
  scan?: ScanProgress
  url: string
  password: string
  error: string
  tokenSaved: boolean
  deviceTokenSaved?: boolean
  starting: boolean
  windows: boolean
}

const props = defineProps<{ website?: boolean }>()
const emit = defineEmits<{ launch: []; updated: []; openLibrary: [] }>()
const websiteOrigin = window.location.origin
const websiteHost = window.location.host
const controller = new AbortController()
const details = ref<SetupDetails>()
const folder = ref('')
const deviceName = ref('')
const server = ref('')
const token = ref('')
const syncEnabled = ref(true)
const enableLAN = ref(false)
const autoStart = ref(false)
const updatingAutoStart = ref(false)
const rescanning = ref(false)
const creatingToken = ref(false)
const error = ref('')
const connecting = ref(true)
const busy = ref(false)
const picking = ref(false)
const copiedField = ref<'url' | 'password' | null>(null)
const scanStartedAt = ref<number | null>(null)
const indexingStartedAt = ref<number | null>(null)
const scanClock = ref(Date.now())
let timer: ReturnType<typeof setTimeout> | undefined

const localLibraryURL = computed(() =>
  details.value?.url ? new URL('/login?local=1', details.value.url).href : '',
)

const serverLibraryURL = computed(() =>
  details.value?.server ? new URL('/library', details.value.server).href : '',
)

const serverDisplayHost = computed(() => {
  const raw = details.value?.server || (props.website ? websiteOrigin : server.value)
  if (!raw) return 'your Ohara server'
  try {
    return new URL(raw).host
  } catch {
    return raw
  }
})

const isRunning = computed(() => Boolean(details.value?.running || details.value?.url))
const effectiveLAN = computed(() => !syncEnabled.value || enableLAN.value)

function formatDuration(totalSeconds: number) {
  const s = Math.max(0, Math.round(totalSeconds))
  if (s < 60) return `${s}s`
  const mins = Math.floor(s / 60)
  const rem = s % 60
  return `${mins}m ${String(rem).padStart(2, '0')}s`
}

const scanPercent = computed(() => {
  const scan = details.value?.scan
  if (!scan) return null
  if (scan.phase === 'saving') return 100
  if (scan.phase === 'indexing' && scan.total > 0) {
    return Math.min(100, Math.round((scan.scanned / scan.total) * 100))
  }
  return null
})

const scanStageLabel = computed(() => {
  const scan = details.value?.scan
  if (!scan) return 'Getting started…'
  if (scan.phase === 'discovering') {
    return scan.total > 0
      ? `Looking for CBZs · ${scan.total.toLocaleString()} found`
      : 'Looking for CBZs'
  }
  if (scan.phase === 'indexing') {
    const base = `${scan.scanned.toLocaleString()} / ${scan.total.toLocaleString()} archives`
    return scan.skipped ? `${base} · ${scan.skipped.toLocaleString()} skipped` : base
  }
  if (scan.phase === 'saving') {
    return scan.total > 0
      ? `Wrapping up · ${scan.total.toLocaleString()} archives`
      : 'Wrapping up'
  }
  return 'Scanning…'
})

const scanTimingLabel = computed(() => {
  if (!scanStartedAt.value) return ''
  const elapsedSec = Math.max(0, Math.floor((scanClock.value - scanStartedAt.value) / 1000))
  const elapsed = formatDuration(elapsedSec)
  const scan = details.value?.scan
  if (
    scan?.phase === 'indexing' &&
    indexingStartedAt.value &&
    scan.total > 0 &&
    scan.scanned >= 3 &&
    scan.scanned < scan.total
  ) {
    const indexElapsed = (scanClock.value - indexingStartedAt.value) / 1000
    if (indexElapsed >= 2) {
      const remaining = Math.round(((scan.total - scan.scanned) / scan.scanned) * indexElapsed)
      if (remaining > 0) return `${elapsed} · ~${formatDuration(remaining)} left`
    }
  }
  return elapsed
})

const scanCurrentItem = computed(() => details.value?.scan?.current || details.value?.folder || '')
const isAuthError = computed(() =>
  Boolean(details.value && !details.value.connected && /401|unauthorized/i.test(details.value.syncError)),
)

async function request(path: string, options: RequestInit = {}) {
  const response = await fetch((props.website ? lanBridge : './') + path, {
    credentials: 'omit',
    redirect: 'error',
    signal: controller.signal,
    ...options,
    headers: props.website ? lanBridgeHeaders : undefined,
  })
  if (!response.ok)
    throw new Error((await response.text()).trim() || 'Ohara could not complete the request.')
  return response
}

async function refresh(connectUntil = 0) {
  clearTimeout(timer)
  try {
    const response = await request('details', {
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(2000)]),
    })
    const previous = details.value
    details.value = (await response.json()) as SetupDetails
    if (!previous || details.value.folder !== previous.folder) folder.value = details.value.folder
    if (!previous) {
      deviceName.value = details.value.deviceName || details.value.defaultDeviceName || 'My PC'
      server.value = details.value.server || (props.website ? websiteOrigin : '')
      autoStart.value = details.value.autoStart
      if (details.value.folder) {
        syncEnabled.value = !!details.value.server
        enableLAN.value = details.value.enableLAN
      } else {
        syncEnabled.value = true
        enableLAN.value = false
      }
    } else if (details.value.autoStart !== previous.autoStart) {
      autoStart.value = details.value.autoStart
    }
    if (details.value.url !== previous?.url) copiedField.value = null
    error.value = details.value.error
    connecting.value = false
    if (details.value.starting) {
      const now = Date.now()
      scanClock.value = now
      if (scanStartedAt.value === null) scanStartedAt.value = now
      if (details.value.scan?.phase === 'indexing' && indexingStartedAt.value === null) {
        indexingStartedAt.value = now
      }
      timer = setTimeout(() => void refresh(), 350)
    } else {
      scanStartedAt.value = null
      indexingStartedAt.value = null
      if (details.value.running && details.value.server) {
        timer = setTimeout(() => void refresh(), 2500)
      }
    }
  } catch {
    if (controller.signal.aborted) return
    if (Date.now() < connectUntil) {
      timer = setTimeout(() => void refresh(connectUntil), 750)
      return
    }
    connecting.value = false
    details.value = undefined
    error.value = props.website
      ? 'Couldn’t connect to the Ohara companion on this PC.'
      : 'Couldn’t reach sharing setup. Reopen Ohara on this PC and try again.'
  }
}

function connect() {
  connecting.value = true
  error.value = ''
  void refresh(Date.now() + (props.website ? 12000 : 0))
}

function launchAgain() {
  emit('launch')
  connect()
}

async function chooseFolder() {
  picking.value = true
  error.value = ''
  try {
    const selected = (await (await request('choose', { method: 'POST' })).json()) as string
    if (selected) folder.value = selected
  } catch (err) {
    if (!controller.signal.aborted) error.value = (err as Error).message
  } finally {
    picking.value = false
  }
}

function toggleSyncEnabled() {
  syncEnabled.value = !syncEnabled.value
  if (!syncEnabled.value) enableLAN.value = true
}

function toggleEnableLAN() {
  if (!syncEnabled.value) return
  enableLAN.value = !enableLAN.value
}

async function toggleAutoStartLive() {
  if (updatingAutoStart.value) return
  const next = !autoStart.value
  updatingAutoStart.value = true
  error.value = ''
  try {
    await request('autostart', {
      method: 'POST',
      body: new URLSearchParams({ enabled: next ? '1' : '0' }),
    })
    autoStart.value = next
    await refresh()
  } catch (err) {
    if (!controller.signal.aborted) error.value = (err as Error).message
  } finally {
    updatingAutoStart.value = false
  }
}

async function updateSharing(start: boolean, forceNewToken = false) {
  busy.value = true
  error.value = ''
  try {
    let deviceToken = token.value.trim()
    const resolvedName = deviceName.value.trim() || details.value?.defaultDeviceName || 'My PC'
    const hasDeviceToken = details.value?.deviceTokenSaved === true

    if (
      start &&
      syncEnabled.value &&
      props.website &&
      (forceNewToken || (!hasDeviceToken && !deviceToken))
    ) {
      creatingToken.value = true
      try {
        const created = await createDevice(resolvedName, controller.signal)
        deviceToken = created.token
      } finally {
        creatingToken.value = false
      }
    }

    const body = start
      ? new URLSearchParams({
          folder: folder.value,
          deviceName: resolvedName,
          server: syncEnabled.value ? (props.website ? websiteOrigin : server.value.trim()) : '',
          token: syncEnabled.value ? deviceToken : '',
          enableLAN: effectiveLAN.value ? '1' : '0',
          ...(details.value?.windows ? { autoStart: autoStart.value ? '1' : '0' } : {}),
        })
      : undefined
    await request(start ? 'start' : 'stop', { method: 'POST', body })
    await refresh()
    if (!error.value) {
      token.value = ''
      emit('updated')
    }
  } catch (err) {
    if (!controller.signal.aborted) error.value = (err as Error).message
  } finally {
    busy.value = false
  }
}

async function reregisterDevice() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await request('stop', { method: 'POST' })
    busy.value = false
    await updateSharing(true, true)
  } catch (err) {
    busy.value = false
    if (!controller.signal.aborted) error.value = (err as Error).message
  }
}

async function triggerRescan() {
  if (rescanning.value || busy.value) return
  rescanning.value = true
  error.value = ''
  try {
    await request('rescan', { method: 'POST' })
    setTimeout(() => {
      if (!controller.signal.aborted) {
        void refresh()
        emit('updated')
      }
      rescanning.value = false
    }, 1000)
  } catch (err) {
    rescanning.value = false
    if (!controller.signal.aborted) error.value = (err as Error).message
  }
}

async function copyField(value: string, field: 'url' | 'password', selector?: string) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    copiedField.value = field
    setTimeout(() => {
      if (copiedField.value === field) copiedField.value = null
    }, 2000)
  } catch {
    if (selector) document.querySelector<HTMLInputElement>(selector)?.select()
  }
}

onMounted(connect)
onBeforeUnmount(() => {
  clearTimeout(timer)
  controller.abort()
})
</script>

<template>
  <div class="space-y-4">
    <p
      v-if="error"
      role="alert"
      class="rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
    >
      {{ error }}
    </p>

    <!-- Connecting / Scanning -->
    <div
      v-if="connecting || details?.starting"
      class="space-y-3.5 rounded-[2px] border border-line-strong bg-elevated p-4"
    >
      <p role="status" class="flex items-center gap-2.5 font-mono text-xs font-bold uppercase text-fg">
        <LoaderCircle class="h-4 w-4 shrink-0 animate-spin text-accent" aria-hidden="true" />
        <span>{{ connecting ? 'Connecting to Ohara on this PC…' : 'Scanning your manga folder…' }}</span>
      </p>
      <p v-if="connecting && website" class="text-xs leading-relaxed text-fg-muted">
        If your browser prompts, allow it to open Ohara and access the local network. Setup will
        continue automatically.
      </p>
      <p v-else-if="details?.starting" class="text-xs leading-relaxed text-fg-muted">
        Indexing the CBZ files in this folder. Your files stay where they are.
      </p>

      <div v-if="details?.starting" class="space-y-2 rounded-[2px] border border-line bg-surface p-3">
        <div class="flex items-baseline justify-between gap-2 font-mono text-[11px] font-bold tabular-nums">
          <span class="text-fg">{{ scanStageLabel }}</span>
          <span v-if="scanPercent !== null" class="shrink-0 text-accent">{{ scanPercent }}%</span>
        </div>

        <div
          class="relative h-1.5 w-full overflow-hidden rounded-[1px] bg-subtle"
          role="progressbar"
          :aria-valuenow="scanPercent ?? undefined"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="scanStageLabel"
        >
          <div
            v-if="scanPercent !== null"
            class="h-full bg-accent transition-[width] duration-200"
            :style="{ width: `${scanPercent}%` }"
          />
          <div v-else class="scan-indeterminate h-full w-1/3 bg-accent" />
        </div>

        <div
          v-if="scanCurrentItem || scanTimingLabel"
          class="flex items-center justify-between gap-2 font-mono text-[11px] text-fg-muted"
        >
          <span class="min-w-0 truncate" :title="scanCurrentItem">{{ scanCurrentItem }}</span>
          <span v-if="scanTimingLabel" class="shrink-0 tabular-nums">{{ scanTimingLabel }}</span>
        </div>
      </div>

      <button
        v-if="details?.starting"
        type="button"
        class="btn-secondary"
        :disabled="busy"
        @click="updateSharing(false)"
      >
        Cancel
      </button>
    </div>

    <!-- Unreachable Companion -->
    <div
      v-else-if="!details && website"
      class="space-y-4 rounded-[2px] border border-line-strong bg-elevated p-4"
    >
      <p class="text-xs leading-relaxed text-fg-muted">
        Setup runs on the Windows PC storing your manga. On first use, download and run the
        companion once to register it, then click <strong class="text-fg">Open Ohara again</strong>.
      </p>
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn-primary" @click="launchAgain">Open Ohara again</button>
        <a href="/downloads/ohara-lan.exe" class="btn-secondary">
          <Download class="h-3.5 w-3.5" aria-hidden="true" />
          <span>Download for Windows</span>
        </a>
      </div>
    </div>

    <!-- Running State -->
    <div v-else-if="isRunning && details" class="space-y-4">
      <div v-if="details.server" class="space-y-4 rounded-[2px] border border-line-strong bg-elevated p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="flex items-center gap-2 font-mono text-xs font-bold uppercase text-fg">
            <span
              class="h-2 w-2 rounded-full"
              :class="details.connected ? 'led-online' : 'led-accent animate-pulse'"
              aria-hidden="true"
            />
            <span>{{ details.connected ? 'LIVE // SERVING' : 'CONNECTING…' }}</span>
          </span>
          <span class="font-mono text-xs font-bold text-accent tabular-nums">
            {{ details.chapters.toLocaleString() }}
            {{ details.chapters === 1 ? 'CH' : 'CHS' }}
          </span>
        </div>

        <dl class="space-y-1.5 border-t border-line pt-3 text-xs">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <dt class="section-stamp">Server</dt>
            <dd class="font-mono text-fg">{{ serverDisplayHost }}</dd>
          </div>
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <dt class="section-stamp">Folder</dt>
            <dd class="break-all font-mono text-fg">{{ details.folder }}</dd>
          </div>
        </dl>

        <div
          v-if="!details.connected && details.syncError"
          role="alert"
          class="space-y-2 rounded-[2px] border border-danger bg-danger-soft p-3 text-xs text-danger"
        >
          <p v-if="isAuthError">This device’s saved token is no longer authorized.</p>
          <p v-else>{{ details.syncError }}</p>
          <button
            v-if="isAuthError && website"
            type="button"
            class="btn-primary text-xs"
            :disabled="busy || creatingToken"
            @click="reregisterDevice"
          >
            {{ creatingToken ? 'Registering…' : 'Re-register & reconnect' }}
          </button>
        </div>

        <div class="flex flex-wrap gap-2">
          <button v-if="website" type="button" class="btn-primary" @click="emit('openLibrary')">
            <span>Open library</span>
            <ArrowRight class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
          <a
            v-else-if="serverLibraryURL"
            :href="serverLibraryURL"
            target="_blank"
            rel="noopener noreferrer"
            class="btn-primary"
          >
            <span>Open library</span>
            <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
          </a>
          <button
            type="button"
            class="btn-secondary"
            :disabled="busy || rescanning"
            @click="triggerRescan"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="rescanning ? 'animate-spin' : ''" aria-hidden="true" />
            <span>{{ rescanning ? 'Rescanning…' : 'Rescan' }}</span>
          </button>
          <button
            type="button"
            class="btn-danger-outline"
            :disabled="busy"
            @click="updateSharing(false)"
          >
            <Square class="h-3.5 w-3.5" aria-hidden="true" />
            <span>Stop</span>
          </button>
        </div>
      </div>

      <button
        v-if="details.windows"
        type="button"
        role="switch"
        :aria-checked="autoStart"
        :disabled="updatingAutoStart"
        class="focus-ring flex w-full items-center justify-between gap-4 rounded-[2px] border border-line bg-surface px-4 py-3 text-left transition-colors hover:bg-elevated/50 disabled:opacity-50"
        @click="toggleAutoStartLive"
      >
        <div>
          <p class="font-display text-sm font-bold uppercase text-fg">Start with Windows</p>
          <p class="mt-0.5 text-xs text-fg-muted">
            Reconnect automatically when you sign in to Windows.
          </p>
        </div>
        <span class="hw-switch" :data-on="autoStart">
          <span class="hw-switch-thumb" />
        </span>
      </button>

      <div v-if="details.url" class="press-card">
        <details :open="!details.server" class="group">
          <summary class="flex list-none items-center justify-between gap-2 px-4 py-3 font-mono text-xs font-bold uppercase tracking-wider text-fg">
            <span class="flex items-center gap-2">
              <Wifi class="h-3.5 w-3.5 text-accent" aria-hidden="true" />
              <span>Direct LAN IP access</span>
            </span>
            <ChevronDown class="h-3.5 w-3.5 text-fg-subtle transition-transform group-open:rotate-180" aria-hidden="true" />
          </summary>
          <div class="space-y-3 border-t border-line p-4">
            <p class="text-xs text-fg-muted">
              Open this address on the same network and sign in as <strong class="text-fg">reader</strong>.
            </p>
            <div class="flex gap-2">
              <input
                id="lan-reader-address"
                aria-label="PC library address"
                :value="details.url"
                readonly
                class="input-field font-mono text-xs"
                @focus="($event.target as HTMLInputElement).select()"
              />
              <button
                type="button"
                class="btn-secondary shrink-0"
                @click="copyField(details.url, 'url', '#lan-reader-address')"
              >
                <Check v-if="copiedField === 'url'" class="h-3.5 w-3.5 text-success" aria-hidden="true" />
                <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{{ copiedField === 'url' ? 'Copied' : 'Copy' }}</span>
              </button>
            </div>
            <div class="space-y-1">
              <span class="section-stamp block">Local reader password</span>
              <div class="flex gap-2">
                <input
                  id="lan-reader-password"
                  :value="details.password"
                  readonly
                  class="input-field font-mono text-xs"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0"
                  @click="copyField(details.password, 'password', '#lan-reader-password')"
                >
                  <Check v-if="copiedField === 'password'" class="h-3.5 w-3.5 text-success" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ copiedField === 'password' ? 'Copied' : 'Copy' }}</span>
                </button>
              </div>
            </div>
            <div class="flex flex-wrap gap-2">
              <a
                :href="localLibraryURL"
                target="_blank"
                rel="noopener noreferrer"
                class="btn-secondary"
              >
                <span>Open LAN library</span>
                <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
              </a>
              <button
                v-if="!details.server"
                type="button"
                class="btn-danger-outline"
                :disabled="busy"
                @click="updateSharing(false)"
              >
                <Square class="h-3.5 w-3.5" aria-hidden="true" />
                <span>Stop sharing</span>
              </button>
            </div>
          </div>
        </details>
      </div>
    </div>

    <!-- Setup Form -->
    <form v-else-if="details" class="space-y-4" @submit.prevent="updateSharing(true)">
      <p class="text-xs leading-relaxed text-fg-muted">
        Pick the folder containing your CBZ files. They stay on this device and stream while online.
      </p>

      <div v-if="syncEnabled" class="space-y-1.5">
        <label for="device-name" class="section-stamp block">Device name</label>
        <input
          id="device-name"
          v-model="deviceName"
          maxlength="80"
          placeholder="Label shown in your library"
          class="input-field font-mono"
        />
      </div>

      <div class="space-y-1.5">
        <label for="lan-folder" class="section-stamp block">Manga folder</label>
        <div class="flex flex-wrap gap-2">
          <input
            id="lan-folder"
            v-model="folder"
            required
            placeholder="Full path to your manga folder"
            class="input-field min-w-44 flex-1 font-mono text-xs"
          />
          <button
            v-if="details.windows"
            type="button"
            class="btn-secondary shrink-0"
            :disabled="picking || busy"
            @click="chooseFolder"
          >
            <FolderOpen class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ picking ? 'Waiting…' : 'Choose…' }}</span>
          </button>
        </div>
      </div>

      <div class="press-card divide-y divide-line">
        <button
          type="button"
          role="switch"
          :aria-checked="syncEnabled"
          class="focus-ring flex w-full items-center justify-between gap-4 px-4 py-3 text-left transition-colors hover:bg-elevated/50"
          @click="toggleSyncEnabled"
        >
          <div>
            <p class="font-display text-sm font-bold uppercase text-fg">
              Sync via {{ website ? websiteHost : 'Ohara server' }}
            </p>
            <p class="mt-0.5 text-xs text-fg-muted">
              Stream this folder from anywhere with synced reading progress.
            </p>
          </div>
          <span class="hw-switch" :data-on="syncEnabled">
            <span class="hw-switch-thumb" />
          </span>
        </button>

        <div v-if="syncEnabled && !website" class="space-y-3 bg-elevated/40 p-4">
          <label class="block space-y-1">
            <span class="section-stamp block">Ohara server URL</span>
            <input
              v-model="server"
              type="url"
              class="input-field font-mono text-xs"
              placeholder="https://your-ohara-server"
              required
            />
          </label>
          <label class="block space-y-1">
            <span class="section-stamp block">Device token</span>
            <input
              v-model="token"
              type="password"
              class="input-field font-mono text-xs"
              :placeholder="
                details.tokenSaved
                  ? 'Saved token (leave blank to keep)'
                  : 'Token from Settings → Connected devices'
              "
              :required="!details.tokenSaved"
            />
          </label>
        </div>

        <button
          type="button"
          role="switch"
          :aria-checked="effectiveLAN"
          :disabled="!syncEnabled"
          class="focus-ring flex w-full items-center justify-between gap-4 px-4 py-3 text-left transition-colors hover:bg-elevated/50 disabled:opacity-60"
          @click="toggleEnableLAN"
        >
          <div>
            <p class="font-display text-sm font-bold uppercase text-fg">Also serve on local LAN IP</p>
            <p class="mt-0.5 text-xs text-fg-muted">
              {{
                syncEnabled
                  ? 'Expose a direct local address on your home Wi-Fi alongside server sync.'
                  : 'Required while server sync is turned off.'
              }}
            </p>
          </div>
          <span class="hw-switch" :data-on="effectiveLAN">
            <span class="hw-switch-thumb" />
          </span>
        </button>

        <button
          v-if="details.windows"
          type="button"
          role="switch"
          :aria-checked="autoStart"
          class="focus-ring flex w-full items-center justify-between gap-4 px-4 py-3 text-left transition-colors hover:bg-elevated/50"
          @click="autoStart = !autoStart"
        >
          <div>
            <p class="font-display text-sm font-bold uppercase text-fg">Start with Windows</p>
            <p class="mt-0.5 text-xs text-fg-muted">
              Reconnect quietly in the background on sign-in.
            </p>
          </div>
          <span class="hw-switch" :data-on="autoStart">
            <span class="hw-switch-thumb" />
          </span>
        </button>
      </div>

      <p
        v-if="syncEnabled && website && !details.deviceTokenSaved"
        class="text-xs text-fg-muted"
      >
        This device will register under your account automatically when sharing starts.
      </p>

      <button type="submit" class="btn-primary" :disabled="busy || picking || creatingToken">
        <Play class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ creatingToken ? 'Registering…' : 'Start sharing' }}</span>
      </button>
    </form>
  </div>
</template>

<style scoped>
.scan-indeterminate {
  animation: scan-slide 1.4s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

@keyframes scan-slide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(350%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .scan-indeterminate {
    animation: none;
    width: 100%;
    opacity: 0.4;
  }
}
</style>
