<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  Copy,
  Download,
  FolderOpen,
  Globe,
  LoaderCircle,
  Play,
  Power,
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
  <div class="space-y-5">
    <p
      v-if="error"
      role="alert"
      class="border-l-4 border-error bg-error-container px-4 py-3 text-sm text-on-error-container"
    >
      {{ error }}
    </p>

    <div
      v-if="connecting || details?.starting"
      class="space-y-4 border border-outline-variant/35 bg-surface-container-low p-5"
    >
      <p role="status" class="flex items-center gap-3 text-sm font-bold text-on-surface">
        <LoaderCircle class="h-4 w-4 shrink-0 animate-spin text-primary" aria-hidden="true" />
        {{ connecting ? 'Connecting to Ohara on this PC…' : 'Scanning your manga folder…' }}
      </p>
      <p v-if="connecting && website" class="text-xs leading-5 text-on-surface-variant">
        If your browser prompts, allow it to open Ohara and access the local network. Setup will
        continue here automatically.
      </p>
      <p v-else-if="details?.starting" class="text-xs leading-5 text-on-surface-variant">
        Going through the CBZs in this folder—your files stay put.
      </p>
      <div
        v-if="details?.starting"
        class="space-y-2.5 border border-outline-variant/25 bg-surface-container-lowest p-3.5"
      >
        <div class="flex items-baseline justify-between gap-3 font-mono text-[11px] tabular-nums">
          <span class="font-bold text-on-surface">{{ scanStageLabel }}</span>
          <span v-if="scanPercent !== null" class="shrink-0 font-bold text-primary">
            {{ scanPercent }}%
          </span>
        </div>

        <div
          class="relative h-1.5 w-full overflow-hidden bg-surface-container-highest"
          role="progressbar"
          :aria-valuenow="scanPercent ?? undefined"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="scanStageLabel"
        >
          <div
            v-if="scanPercent !== null"
            class="h-full bg-primary-container transition-[width] duration-200 ease-out"
            :style="{ width: `${scanPercent}%` }"
          />
          <div
            v-else
            class="scan-indeterminate h-full w-1/3 bg-primary-container/85"
          />
        </div>

        <div
          v-if="scanCurrentItem || scanTimingLabel"
          class="flex items-center justify-between gap-3 font-mono text-[11px] text-on-surface-variant"
        >
          <span class="min-w-0 truncate" :title="scanCurrentItem">{{ scanCurrentItem }}</span>
          <span v-if="scanTimingLabel" class="shrink-0 tabular-nums">{{ scanTimingLabel }}</span>
        </div>
      </div>
      <button
        v-if="details?.starting"
        type="button"
        class="btn-secondary px-4 py-2 text-xs font-bold uppercase tracking-wider"
        :disabled="busy"
        @click="updateSharing(false)"
      >
        Cancel
      </button>
    </div>

    <div
      v-else-if="!details && website"
      class="space-y-4 border border-outline-variant/35 bg-surface-container-low p-5"
    >
      <p class="text-sm leading-6 text-on-surface-variant">
        Setup runs on the Windows PC that stores your manga. If this is your first time, download
        and run the companion once to register it, then click
        <strong class="text-on-surface">Open Ohara again</strong>.
      </p>
      <div class="flex flex-wrap gap-2.5">
        <button
          type="button"
          class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
          @click="launchAgain"
        >
          Open Ohara again
        </button>
        <a
          href="/downloads/ohara-lan.exe"
          class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
        >
          <Download class="h-3.5 w-3.5" aria-hidden="true" />
          Download for Windows
        </a>
      </div>
    </div>

    <div v-else-if="isRunning && details" class="space-y-4">
      <div
        v-if="details.server"
        class="space-y-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-5"
        :class="details.connected ? 'border-l-primary-container' : 'border-l-secondary'"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="flex items-center gap-2.5 font-mono text-[11px] font-bold uppercase tracking-widest text-on-surface">
            <span
              class="h-2.5 w-2.5 shrink-0"
              :class="
                details.connected
                  ? 'bg-primary-container shadow-[0_0_8px_var(--color-primary-container)]'
                  : 'animate-pulse bg-secondary'
              "
              aria-hidden="true"
            />
            {{ details.connected ? 'LIVE · SERVING VIA SERVER' : 'CONNECTING TO SERVER…' }}
          </span>
          <span
            class="border border-outline-variant/35 bg-surface-container-lowest px-2.5 py-0.5 font-mono text-[10px] font-bold uppercase tracking-widest text-primary tabular-nums"
          >
            {{ details.chapters.toLocaleString() }}
            {{ details.chapters === 1 ? 'CHAPTER' : 'CHAPTERS' }}
          </span>
        </div>

        <dl class="grid gap-2 border-t border-outline-variant/20 pt-3 text-xs">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <dt class="font-mono text-[10px] uppercase tracking-widest text-on-surface-variant">
              Server
            </dt>
            <dd class="font-mono font-bold text-on-surface">{{ serverDisplayHost }}</dd>
          </div>
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <dt class="font-mono text-[10px] uppercase tracking-widest text-on-surface-variant">
              Folder
            </dt>
            <dd class="wrap-anywhere font-mono text-on-surface">{{ details.folder }}</dd>
          </div>
        </dl>

        <div
          v-if="!details.connected && details.syncError"
          role="alert"
          class="space-y-2.5 border-l-2 border-error bg-error-container/30 px-3 py-2.5 text-xs text-error"
        >
          <p v-if="isAuthError">
            This device’s saved token is no longer authorized (for example, an older LAN-only token
            or a removed device).
          </p>
          <p v-else>{{ details.syncError }}</p>
          <button
            v-if="isAuthError && website"
            type="button"
            class="btn-primary px-3.5 py-2 text-[10px] font-bold uppercase tracking-wider"
            :disabled="busy || creatingToken"
            @click="reregisterDevice"
          >
            {{ creatingToken ? 'Registering…' : 'Re-register & reconnect' }}
          </button>
        </div>

        <p class="text-xs leading-5 text-on-surface-variant">
          Keep this device awake and the companion running while reading. You can safely close this
          setup window.
        </p>

        <div class="flex flex-wrap items-center gap-2.5 pt-1">
          <button
            v-if="website"
            type="button"
            class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
            @click="emit('openLibrary')"
          >
            Open library <ArrowRight class="h-4 w-4" aria-hidden="true" />
          </button>
          <a
            v-else-if="serverLibraryURL"
            :href="serverLibraryURL"
            target="_blank"
            rel="noopener noreferrer"
            class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
          >
            Open library <ArrowUpRight class="h-4 w-4" aria-hidden="true" />
          </a>
          <button
            type="button"
            class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
            :disabled="busy || rescanning"
            @click="triggerRescan"
          >
            <RefreshCw
              class="h-3.5 w-3.5 text-primary"
              :class="rescanning ? 'animate-spin' : ''"
              aria-hidden="true"
            />
            {{ rescanning ? 'Rescanning…' : 'Rescan folder' }}
          </button>
          <button
            type="button"
            class="btn-danger-outline px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
            :disabled="busy"
            @click="updateSharing(false)"
          >
            <Square class="h-3.5 w-3.5" aria-hidden="true" /> Stop sharing
          </button>
        </div>
      </div>

      <button
        v-if="details.windows"
        type="button"
        role="switch"
        :aria-checked="autoStart"
        :disabled="updatingAutoStart"
        class="sharp-focus flex w-full items-start justify-between gap-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-4 text-left transition-[background-color,border-color] duration-150 enabled:hover:border-outline/60 enabled:hover:bg-surface-container-highest disabled:opacity-60"
        :class="autoStart ? 'border-l-primary-container' : 'border-l-outline-variant/50'"
        @click="toggleAutoStartLive"
      >
        <div class="space-y-1">
          <p class="flex items-center gap-2 font-mono text-[10px] font-bold uppercase tracking-widest text-on-surface-variant">
            <Power class="h-3.5 w-3.5 text-primary" aria-hidden="true" />
            WINDOWS_STARTUP
          </p>
          <p class="text-sm font-bold uppercase tracking-tight text-on-surface">
            Start automatically with Windows
          </p>
          <p class="text-xs leading-5 text-on-surface-variant">
            {{
              autoStart
                ? 'This device will reconnect and serve automatically whenever you sign in to Windows.'
                : 'Off. After a PC restart, reopen Ohara to bring this device back online.'
            }}
          </p>
        </div>
        <div
          class="relative mt-0.5 h-6 w-11 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
        >
          <div
            class="h-4.5 w-4.5 transition-[transform,background-color] duration-150 ease-out"
            :class="
              autoStart
                ? 'translate-x-5 bg-primary-container'
                : 'translate-x-0 bg-outline-variant/60'
            "
          />
        </div>
      </button>

      <div
        v-if="details.url"
        class="border border-outline-variant/35 bg-surface-container p-4 text-sm"
      >
        <details :open="!details.server">
          <summary
            class="flex cursor-pointer items-center justify-between font-mono text-[11px] font-bold uppercase tracking-widest text-on-surface transition-colors hover:text-primary"
          >
            <span class="flex items-center gap-2">
              <Wifi class="h-3.5 w-3.5 text-primary" aria-hidden="true" />
              Direct LAN IP access
            </span>
          </summary>
          <div class="mt-4 space-y-3 border-t border-outline-variant/20 pt-4">
            <p class="text-xs leading-5 text-on-surface-variant">
              On the same Wi-Fi or wired network, open this address and sign in as
              <strong class="text-on-surface">reader</strong> with the local password below.
            </p>
            <div class="flex gap-1.5">
              <input
                id="lan-reader-address"
                aria-label="PC library address"
                :value="details.url"
                readonly
                class="sharp-focus min-w-0 flex-1 border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 font-mono text-xs text-on-surface"
                @focus="($event.target as HTMLInputElement).select()"
              />
              <button
                type="button"
                class="btn-secondary shrink-0 px-3 text-[10px] font-bold uppercase tracking-wider"
                :class="copiedField === 'url' ? 'border-primary-container text-primary' : ''"
                @click="copyField(details.url, 'url', '#lan-reader-address')"
              >
                <Check v-if="copiedField === 'url'" class="h-3.5 w-3.5" aria-hidden="true" />
                <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                {{ copiedField === 'url' ? 'Copied' : 'Copy' }}
              </button>
            </div>
            <div class="space-y-1">
              <span class="block font-mono text-[10px] font-bold uppercase tracking-widest text-secondary">
                Local reader password
              </span>
              <div class="flex gap-1.5">
                <input
                  id="lan-reader-password"
                  :value="details.password"
                  readonly
                  class="sharp-focus min-w-0 flex-1 border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 font-mono text-xs text-on-surface"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0 px-3 text-[10px] font-bold uppercase tracking-wider"
                  :class="copiedField === 'password' ? 'border-primary-container text-primary' : ''"
                  @click="copyField(details.password, 'password', '#lan-reader-password')"
                >
                  <Check v-if="copiedField === 'password'" class="h-3.5 w-3.5" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  {{ copiedField === 'password' ? 'Copied' : 'Copy' }}
                </button>
              </div>
            </div>
            <div class="flex flex-wrap gap-2 pt-1">
              <a
                :href="localLibraryURL"
                target="_blank"
                rel="noopener noreferrer"
                class="btn-secondary px-4 py-2 text-xs font-bold uppercase tracking-wider"
              >
                Open LAN library <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
              </a>
              <button
                v-if="!details.server"
                type="button"
                class="btn-danger-outline px-4 py-2 text-xs font-bold uppercase tracking-wider"
                :disabled="busy"
                @click="updateSharing(false)"
              >
                <Square class="h-3.5 w-3.5" aria-hidden="true" /> Stop sharing
              </button>
            </div>
          </div>
        </details>
      </div>
    </div>

    <form v-else-if="details" class="space-y-4" @submit.prevent="updateSharing(true)">
      <p class="text-xs leading-5 text-on-surface-variant">
        Pick the folder with your CBZs. Files stay on this device and stream through your Ohara
        server whenever it’s online.
      </p>

      <div v-if="syncEnabled">
        <label
          for="device-name"
          class="mb-1.5 block font-mono text-[10px] font-bold uppercase tracking-widest text-secondary"
          >Device name</label
        >
        <input
          id="device-name"
          v-model="deviceName"
          maxlength="80"
          placeholder="Label shown in your library"
          class="sharp-focus w-full border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 text-sm text-on-surface"
        />
      </div>

      <div>
        <label
          for="lan-folder"
          class="mb-1.5 block font-mono text-[10px] font-bold uppercase tracking-widest text-secondary"
          >Manga folder</label
        >
        <div class="flex flex-wrap gap-2">
          <input
            id="lan-folder"
            v-model="folder"
            required
            placeholder="Full path to your manga folder"
            class="sharp-focus min-w-40 flex-1 border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 font-mono text-sm text-on-surface"
          />
          <button
            v-if="details.windows"
            type="button"
            class="btn-secondary min-h-11 px-3.5 text-xs font-bold uppercase tracking-wider"
            :disabled="picking || busy"
            @click="chooseFolder"
          >
            <FolderOpen class="h-4 w-4 text-primary" aria-hidden="true" />
            {{ picking ? 'Waiting…' : 'Choose folder…' }}
          </button>
        </div>
      </div>

      <div class="space-y-2.5">
        <button
          type="button"
          role="switch"
          :aria-checked="syncEnabled"
          class="sharp-focus flex w-full items-start justify-between gap-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-4 text-left transition-[background-color,border-color] duration-150 hover:border-outline/60 hover:bg-surface-container-highest"
          :class="syncEnabled ? 'border-l-primary-container' : 'border-l-outline-variant/50'"
          @click="toggleSyncEnabled"
        >
          <div class="space-y-1">
            <p class="flex items-center gap-2 font-mono text-[10px] font-bold uppercase tracking-widest text-secondary">
              <Globe class="h-3.5 w-3.5" aria-hidden="true" />
              PRIMARY_MODE · RECOMMENDED
            </p>
            <p class="text-sm font-bold uppercase tracking-tight text-on-surface">
              Sync &amp; serve via {{ website ? websiteHost : 'Ohara server' }}
            </p>
            <p class="text-xs leading-5 text-on-surface-variant">
              Read this folder from anywhere through your Ohara server, with progress synced across
              devices.
            </p>
          </div>
          <div
            class="relative mt-0.5 h-6 w-11 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
          >
            <div
              class="h-4.5 w-4.5 transition-[transform,background-color] duration-150 ease-out"
              :class="
                syncEnabled
                  ? 'translate-x-5 bg-primary-container'
                  : 'translate-x-0 bg-outline-variant/60'
              "
            />
          </div>
        </button>

        <div
          v-if="syncEnabled && !website"
          class="space-y-3 border border-outline-variant/25 bg-surface-container p-4"
        >
          <label class="block">
            <span
              class="mb-1.5 block font-mono text-[10px] font-bold uppercase tracking-widest text-secondary"
              >Ohara server URL</span
            >
            <input
              v-model="server"
              type="url"
              class="sharp-focus w-full border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 font-mono text-sm text-on-surface"
              placeholder="Base HTTPS URL of your Ohara server"
              required
            />
          </label>
          <label class="block">
            <span
              class="mb-1.5 block font-mono text-[10px] font-bold uppercase tracking-widest text-secondary"
              >Device token</span
            >
            <input
              v-model="token"
              type="password"
              class="sharp-focus w-full border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 font-mono text-sm text-on-surface"
              :placeholder="
                details.tokenSaved
                  ? 'Saved token (leave blank to keep it)'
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
          class="sharp-focus flex w-full items-start justify-between gap-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-4 text-left transition-[background-color,border-color] duration-150 enabled:hover:border-outline/60 enabled:hover:bg-surface-container-highest disabled:opacity-75"
          :class="effectiveLAN ? 'border-l-primary-container' : 'border-l-outline-variant/50'"
          @click="toggleEnableLAN"
        >
          <div class="space-y-1">
            <p class="flex items-center gap-2 font-mono text-[10px] font-bold uppercase tracking-widest text-on-surface-variant">
              <Wifi class="h-3.5 w-3.5" aria-hidden="true" />
              OPTIONAL_FALLBACK
            </p>
            <p class="text-sm font-bold uppercase tracking-tight text-on-surface">
              Also serve on local LAN IP
            </p>
            <p class="text-xs leading-5 text-on-surface-variant">
              {{
                syncEnabled
                  ? 'Also serve a direct local network address on your home Wi-Fi alongside server sync.'
                  : 'Required while server sync is turned off.'
              }}
            </p>
          </div>
          <div
            class="relative mt-0.5 h-6 w-11 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
          >
            <div
              class="h-4.5 w-4.5 transition-[transform,background-color] duration-150 ease-out"
              :class="
                effectiveLAN
                  ? 'translate-x-5 bg-primary-container'
                  : 'translate-x-0 bg-outline-variant/60'
              "
            />
          </div>
        </button>

        <button
          v-if="details.windows"
          type="button"
          role="switch"
          :aria-checked="autoStart"
          class="sharp-focus flex w-full items-start justify-between gap-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-4 text-left transition-[background-color,border-color] duration-150 hover:border-outline/60 hover:bg-surface-container-highest"
          :class="autoStart ? 'border-l-primary-container' : 'border-l-outline-variant/50'"
          @click="autoStart = !autoStart"
        >
          <div class="space-y-1">
            <p class="flex items-center gap-2 font-mono text-[10px] font-bold uppercase tracking-widest text-on-surface-variant">
              <Power class="h-3.5 w-3.5 text-primary" aria-hidden="true" />
              WINDOWS_STARTUP
            </p>
            <p class="text-sm font-bold uppercase tracking-tight text-on-surface">
              Start automatically with Windows
            </p>
            <p class="text-xs leading-5 text-on-surface-variant">
              Reconnect quietly in the background whenever you sign in to Windows.
            </p>
          </div>
          <div
            class="relative mt-0.5 h-6 w-11 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
          >
            <div
              class="h-4.5 w-4.5 transition-[transform,background-color] duration-150 ease-out"
              :class="
                autoStart
                  ? 'translate-x-5 bg-primary-container'
                  : 'translate-x-0 bg-outline-variant/60'
              "
            />
          </div>
        </button>
      </div>

      <p
        v-if="syncEnabled && website && !details.deviceTokenSaved"
        class="text-xs text-on-surface-variant"
      >
        This device will be registered automatically under your account when you start sharing.
      </p>

      <button
        type="submit"
        class="btn-primary w-full px-5 py-3 text-xs font-bold uppercase tracking-wider sm:w-auto"
        :disabled="busy || picking || creatingToken"
      >
        <Play class="h-4 w-4" aria-hidden="true" />
        {{ creatingToken ? 'Registering device…' : 'Start sharing' }}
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
