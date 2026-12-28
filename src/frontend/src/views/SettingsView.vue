<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from '../stores/preferences'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { useTheme } from '../composables/useTheme'
import { createLANToken, revokeLANToken } from '../api/lan'
import {
  approvePairing,
  denyPairing,
  fetchPairingInfo,
  type DeviceInfo,
  type PairingInfo,
} from '../api/devices'
import LANSetupPanel from '../components/LANSetupPanel.vue'
import {
  Check,
  ChevronDown,
  Copy,
  Download,
  Laptop,
  Moon,
  Pencil,
  Plus,
  RefreshCw,
  Sun,
  Terminal,
  Trash2,
  X,
} from 'lucide-vue-next'

const preferencesStore = usePreferencesStore()
const auth = useAuthStore()
const deviceStore = useDeviceStore()
const route = useRoute()
const router = useRouter()
const { isLight, toggleTheme } = useTheme()
const { rightToLeftSwipeForManga, scrollReadingForManga, isLoading, error } =
  storeToRefs(preferencesStore)
const { devices, loading: devicesLoading, onlineCount } = storeToRefs(deviceStore)

const isSavingPreference = ref(false)
const preferenceError = computed(() => error.value)
const isLoadingPreferences = computed(() => isLoading.value && !preferencesStore.hasLoaded)

const lanToken = ref('')
const lanStatus = ref('')
const lanBusy = ref(false)
const lanDialog = ref<HTMLDialogElement>()
const lanDialogOpen = ref(false)
const pcLibrary = ref<HTMLElement>()

const devicesError = ref('')
const newDeviceName = ref('')
const createdDeviceToken = ref('')
const createdDeviceName = ref('')
const deviceBusy = ref(false)
const renamingDeviceId = ref<number | null>(null)
const renamingDeviceName = ref('')
const confirmingDeleteId = ref<number | null>(null)
const copiedField = ref<'env' | 'cmd' | 'lan' | null>(null)
const originURL = window.location.origin
const originHost = window.location.host

const pairCodeInput = ref('')
const showManualPair = ref(false)
const pendingPair = ref<PairingInfo | null>(null)
const pairDeviceName = ref('')
const pairBusy = ref(false)
const pairError = ref('')
const pairSuccess = ref('')

async function lookupPairCode(rawCode: string) {
  const code = rawCode.trim()
  if (!code) return
  pairBusy.value = true
  pairError.value = ''
  pairSuccess.value = ''
  try {
    const info = await fetchPairingInfo(code)
    pendingPair.value = info
    pairDeviceName.value = info.name
    showManualPair.value = false
    pcLibrary.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  } catch {
    pendingPair.value = null
    pairError.value = `Pairing code “${code}” is invalid or expired. Start pairing again in Ohara Companion.`
  } finally {
    pairBusy.value = false
  }
}

async function handleApprovePair() {
  if (!pendingPair.value || pairBusy.value) return
  pairBusy.value = true
  pairError.value = ''
  try {
    const { device } = await approvePairing(pendingPair.value.code, pairDeviceName.value.trim())
    pendingPair.value = null
    pairCodeInput.value = ''
    pairSuccess.value = `Paired “${device.name}”. It will connect automatically in a few seconds.`
    await loadDevices()
    if (route.query.pair) {
      void router.replace({ path: '/settings', hash: '#pc-library' })
    }
  } catch (err) {
    pairError.value = err instanceof Error ? err.message : 'Could not approve pairing.'
  } finally {
    pairBusy.value = false
  }
}

async function handleDenyPair() {
  if (!pendingPair.value || pairBusy.value) return
  pairBusy.value = true
  try {
    await denyPairing(pendingPair.value.code)
    pendingPair.value = null
    if (route.query.pair) {
      void router.replace({ path: '/settings', hash: '#pc-library' })
    }
  } finally {
    pairBusy.value = false
  }
}

const envSnippet = computed(() =>
  createdDeviceToken.value ? `OHARA_DEVICE_TOKEN=${createdDeviceToken.value}` : '',
)
const cliSnippet = computed(
  () => `ohara sync --server ${originURL} --folder "/path/to/manga"`,
)

async function loadDevices() {
  if (auth.user?.lan) return
  devicesError.value = ''
  try {
    await deviceStore.fetchDevices()
  } catch {
    devicesError.value = 'Could not load connected devices.'
  }
}

async function addManualDevice() {
  const name = newDeviceName.value.trim()
  if (!name || deviceBusy.value) return
  deviceBusy.value = true
  devicesError.value = ''
  createdDeviceToken.value = ''
  copiedField.value = null
  try {
    const res = await deviceStore.createDevice(name)
    createdDeviceToken.value = res.token
    createdDeviceName.value = res.device.name
    newDeviceName.value = ''
  } catch {
    devicesError.value = 'Could not register device.'
  } finally {
    deviceBusy.value = false
  }
}

function startRenameDevice(device: DeviceInfo) {
  confirmingDeleteId.value = null
  renamingDeviceId.value = device.id
  renamingDeviceName.value = device.name
}

async function submitRenameDevice(id: number) {
  const name = renamingDeviceName.value.trim()
  if (!name || deviceBusy.value) return
  deviceBusy.value = true
  devicesError.value = ''
  try {
    await deviceStore.renameDevice(id, name)
    renamingDeviceId.value = null
  } catch {
    devicesError.value = 'Could not rename device.'
  } finally {
    deviceBusy.value = false
  }
}

function requestRemoveDevice(device: DeviceInfo) {
  renamingDeviceId.value = null
  confirmingDeleteId.value = device.id
}

async function confirmRemoveDevice(device: DeviceInfo) {
  if (deviceBusy.value) return
  deviceBusy.value = true
  devicesError.value = ''
  try {
    await deviceStore.deleteDevice(device.id)
    confirmingDeleteId.value = null
  } catch {
    devicesError.value = `Could not remove “${device.name}”.`
  } finally {
    deviceBusy.value = false
  }
}

async function copyText(text: string, field: 'env' | 'cmd' | 'lan') {
  try {
    await navigator.clipboard.writeText(text)
    copiedField.value = field
    setTimeout(() => {
      if (copiedField.value === field) copiedField.value = null
    }, 2000)
  } catch {
    // Fallback handled by readonly input selection.
  }
}

function formatLastSeen(value: string | null) {
  if (!value) return 'Never connected'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Recently'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(
    date,
  )
}

function openLANSetup() {
  lanDialogOpen.value = true
  lanDialog.value?.showModal()
}

function handleSetupDialogClose() {
  lanDialogOpen.value = false
  void loadDevices()
}

function openLibraryFromSetup() {
  lanDialog.value?.close()
  void router.push('/library')
}

function launchLANCompanion() {
  window.location.href = 'ohara-lan://setup'
}

async function changeLANToken(revoke: boolean) {
  lanBusy.value = true
  lanToken.value = ''
  lanStatus.value = ''
  try {
    if (revoke) {
      await revokeLANToken()
      lanStatus.value = 'LAN sync token revoked.'
    } else {
      lanToken.value = (await createLANToken()).token
      lanStatus.value = 'New token created. Any previous token is now invalid.'
    }
  } catch {
    lanStatus.value = 'Could not update the LAN sync token. Please try again.'
  } finally {
    lanBusy.value = false
  }
}

onMounted(() => {
  if (route.hash === '#pc-library') pcLibrary.value?.scrollIntoView()
  if (!preferencesStore.hasLoaded) {
    void preferencesStore.loadPreferences()
  }
  void loadDevices()
  if (typeof route.query.pair === 'string' && route.query.pair.trim() && !auth.user?.lan) {
    void lookupPairCode(route.query.pair)
  }
})

watch(
  () => route.query.pair,
  (code) => {
    if (typeof code === 'string' && code.trim() && !auth.user?.lan) {
      void lookupPairCode(code)
    }
  },
)

async function toggleRightToLeftSwipeForManga() {
  if (scrollReadingForManga.value || isLoadingPreferences.value || isSavingPreference.value) return
  isSavingPreference.value = true
  try {
    await preferencesStore.setRightToLeftSwipeForManga(!rightToLeftSwipeForManga.value)
  } catch {
    // Store rolls back optimistic state.
  } finally {
    isSavingPreference.value = false
  }
}

async function toggleScrollReadingForManga() {
  if (isLoadingPreferences.value || isSavingPreference.value) return
  isSavingPreference.value = true
  try {
    await preferencesStore.setScrollReadingForManga(!scrollReadingForManga.value)
  } catch {
    // Store rolls back optimistic state.
  } finally {
    isSavingPreference.value = false
  }
}
</script>

<template>
  <main class="min-h-0 flex-1 overflow-y-auto px-4 py-6 md:px-8 md:py-8">
    <div class="mx-auto max-w-3xl space-y-8 pb-8">
      <header class="border-b-2 border-line-strong pb-4">
        <p class="section-stamp mb-1">Configuration</p>
        <h1 class="font-display text-2xl font-bold uppercase tracking-tight leading-none text-fg md:text-3xl">
          Settings
        </h1>
      </header>

      <!-- Appearance -->
      <section class="space-y-3" aria-labelledby="appearance-heading">
        <h2 id="appearance-heading" class="section-stamp text-fg">Surface Theme</h2>

        <div class="press-card divide-y divide-line">
          <div class="flex items-center justify-between gap-4 px-5 py-4">
            <div class="min-w-0">
              <p class="font-display text-sm font-bold uppercase text-fg">Display Palette</p>
              <p class="mt-0.5 text-xs text-fg-muted">
                Switch between matte charcoal dark and archival paper light. Saved locally.
              </p>
            </div>

            <button
              type="button"
              role="switch"
              :aria-checked="isLight"
              :aria-label="isLight ? 'Switch to dark mode' : 'Switch to light mode'"
              class="btn-secondary shrink-0 px-3 py-1.5"
              @click="toggleTheme"
            >
              <Sun v-if="isLight" class="h-3.5 w-3.5 text-accent" :stroke-width="2" aria-hidden="true" />
              <Moon v-else class="h-3.5 w-3.5 text-accent" :stroke-width="2" aria-hidden="true" />
              <span>{{ isLight ? 'Light' : 'Dark' }}</span>
            </button>
          </div>
        </div>
      </section>

      <!-- Reading Preferences -->
      <section class="space-y-3" aria-labelledby="reading-heading">
        <h2 id="reading-heading" class="section-stamp text-fg">Reader Controls</h2>

        <div
          v-if="preferenceError"
          role="alert"
          class="rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
        >
          {{ preferenceError }}
        </div>

        <div class="press-card divide-y divide-line">
          <button
            type="button"
            role="switch"
            :aria-checked="scrollReadingForManga"
            aria-label="Scroll reading for manga"
            :disabled="isLoadingPreferences || isSavingPreference"
            class="focus-ring flex w-full items-center justify-between gap-4 px-5 py-4 text-left transition-colors hover:bg-elevated/50 disabled:opacity-50"
            @click="toggleScrollReadingForManga"
          >
            <div class="min-w-0">
              <p class="font-display text-sm font-bold uppercase text-fg">Continuous scroll</p>
              <p class="mt-0.5 text-xs text-fg-muted">
                Scroll vertically through pages instead of flipping one page at a time.
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2.5">
              <span class="hidden font-mono text-[10px] font-bold uppercase text-fg-subtle sm:inline">
                {{ scrollReadingForManga ? '[ ON ]' : '[ OFF ]' }}
              </span>
              <span class="hw-switch" :data-on="scrollReadingForManga">
                <span class="hw-switch-thumb" />
              </span>
            </div>
          </button>

          <button
            type="button"
            role="switch"
            :aria-checked="rightToLeftSwipeForManga"
            aria-label="Right to left swipe for manga"
            :disabled="scrollReadingForManga || isLoadingPreferences || isSavingPreference"
            class="focus-ring flex w-full items-center justify-between gap-4 px-5 py-4 text-left transition-colors hover:bg-elevated/50 disabled:opacity-45"
            @click="toggleRightToLeftSwipeForManga"
          >
            <div class="min-w-0">
              <p class="font-display text-sm font-bold uppercase text-fg">Right-to-left pages</p>
              <p class="mt-0.5 text-xs text-fg-muted">
                Traditional manga reading order when using paged mode.
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2.5">
              <span class="hidden font-mono text-[10px] font-bold uppercase text-fg-subtle sm:inline">
                {{ rightToLeftSwipeForManga && !scrollReadingForManga ? '[ ON ]' : '[ OFF ]' }}
              </span>
              <span
                class="hw-switch"
                :data-on="rightToLeftSwipeForManga && !scrollReadingForManga"
              >
                <span class="hw-switch-thumb" />
              </span>
            </div>
          </button>
        </div>
      </section>

      <!-- Connected Devices -->
      <section
        v-if="!auth.user?.lan"
        id="pc-library"
        ref="pcLibrary"
        class="space-y-4"
        aria-labelledby="devices-heading"
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 id="devices-heading" class="section-stamp text-fg">Connected Devices</h2>
            <p class="mt-1 text-xs text-fg-muted">
              Stream local CBZ folders through
              <span class="font-mono font-semibold text-fg">{{ originHost }}</span> without re-uploading.
            </p>
          </div>

          <div class="flex items-center gap-2">
            <span class="inline-flex items-center gap-1.5 rounded-[2px] border border-line-strong bg-surface px-2.5 py-1 font-mono text-[11px] font-bold uppercase text-fg tabular-nums">
              <span
                class="h-2 w-2 rounded-full"
                :class="onlineCount > 0 ? 'led-online' : 'bg-fg-subtle'"
                aria-hidden="true"
              />
              {{ onlineCount }}/{{ devices.length }} ONLINE
            </span>
            <button
              type="button"
              class="btn-icon h-8 w-8"
              aria-label="Refresh connected devices"
              :disabled="devicesLoading"
              @click="loadDevices"
            >
              <RefreshCw
                class="h-3.5 w-3.5"
                :class="devicesLoading ? 'animate-spin text-accent' : ''"
                :stroke-width="2"
                aria-hidden="true"
              />
            </button>
          </div>
        </div>

        <p
          v-if="devicesError"
          role="alert"
          class="rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
        >
          {{ devicesError }}
        </p>

        <p
          v-if="pairError"
          role="alert"
          class="rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
        >
          {{ pairError }}
        </p>

        <p
          v-if="pairSuccess"
          role="status"
          class="rounded-[2px] border border-success/50 bg-success-soft px-3.5 py-2.5 font-mono text-xs text-success"
        >
          {{ pairSuccess }}
        </p>

        <!-- Active Device-Code Pairing Approval Card -->
        <form
          v-if="pendingPair"
          class="press-frame space-y-4 border-l-4 border-l-accent p-5"
          @submit.prevent="handleApprovePair"
        >
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div>
              <p class="section-stamp text-accent">Pair Request // Verify Code</p>
              <h3 class="mt-0.5 font-display text-lg font-bold uppercase text-fg">
                Approve this PC?
              </h3>
            </div>
            <span class="rounded-[2px] border border-line-strong bg-elevated px-3 py-1 font-mono text-sm font-bold tracking-widest text-accent">
              {{ pendingPair.code }}
            </span>
          </div>

          <p class="text-xs leading-relaxed text-fg-muted">
            Confirm this code matches the one shown in Ohara Companion on your computer.
          </p>

          <div class="space-y-1.5">
            <label for="pair-device-name" class="section-stamp block">Device name</label>
            <input
              id="pair-device-name"
              v-model="pairDeviceName"
              maxlength="80"
              required
              class="input-field max-w-sm font-mono text-sm"
            />
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button type="submit" class="btn-primary" :disabled="pairBusy">
              <Check class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
              <span>{{ pairBusy ? 'Approving…' : 'Approve device' }}</span>
            </button>
            <button type="button" class="btn-ghost" :disabled="pairBusy" @click="handleDenyPair">
              Deny
            </button>
          </div>
        </form>

        <!-- Registered Devices List -->
        <div v-if="devices.length > 0" class="press-card divide-y divide-line">
          <article v-for="device in devices" :key="device.id" class="space-y-3 px-5 py-4">
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <form
                  v-if="renamingDeviceId === device.id"
                  class="flex flex-wrap items-center gap-2"
                  @submit.prevent="submitRenameDevice(device.id)"
                >
                  <input
                    v-model="renamingDeviceName"
                    maxlength="80"
                    required
                    aria-label="New device name"
                    class="input-field max-w-xs py-1.5 font-mono text-sm"
                    @keydown.escape="renamingDeviceId = null"
                  />
                  <button type="submit" class="btn-primary py-1.5 text-xs" :disabled="deviceBusy">
                    Save
                  </button>
                  <button type="button" class="btn-ghost py-1.5 text-xs" @click="renamingDeviceId = null">
                    Cancel
                  </button>
                </form>

                <template v-else>
                  <div class="flex items-center gap-2">
                    <span
                      class="h-2 w-2 shrink-0 rounded-full"
                      :class="device.online ? 'led-online' : 'bg-fg-subtle'"
                      aria-hidden="true"
                    />
                    <h3 class="truncate font-display text-sm font-bold uppercase text-fg" :title="device.name">
                      {{ device.name }}
                    </h3>
                  </div>
                  <p class="mt-1 font-mono text-[11px] text-fg-muted tabular-nums">
                    {{ device.chapterCount.toLocaleString() }}
                    {{ device.chapterCount === 1 ? 'CHAPTER' : 'CHAPTERS' }}
                    ·
                    {{
                      device.online ? 'LIVE TUNNEL' : `LAST SEEN ${formatLastSeen(device.lastSeenAt)}`
                    }}
                  </p>
                </template>
              </div>

              <div class="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  class="btn-icon h-8 w-8"
                  :aria-label="`Rename ${device.name}`"
                  :disabled="deviceBusy"
                  @click="startRenameDevice(device)"
                >
                  <Pencil class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  class="btn-icon h-8 w-8 hover:text-danger"
                  :aria-label="`Remove ${device.name}`"
                  :disabled="deviceBusy"
                  @click="requestRemoveDevice(device)"
                >
                  <Trash2 class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                </button>
              </div>
            </div>

            <div
              v-if="confirmingDeleteId === device.id"
              class="flex flex-wrap items-center justify-between gap-2 rounded-[2px] border border-danger bg-danger-soft px-3 py-2 text-xs"
            >
              <span class="font-mono text-fg">Remove device and revoke token?</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="btn-danger px-2.5 py-1 text-[11px]"
                  :disabled="deviceBusy"
                  @click="confirmRemoveDevice(device)"
                >
                  Remove
                </button>
                <button
                  type="button"
                  class="btn-ghost px-2 py-1 text-[11px]"
                  @click="confirmingDeleteId = null"
                >
                  Cancel
                </button>
              </div>
            </div>
          </article>
        </div>

        <div
          v-else-if="!devicesLoading"
          class="flex items-center gap-3 rounded-[2px] border border-dashed border-line-strong bg-surface px-5 py-5"
        >
          <Laptop class="h-5 w-5 shrink-0 text-accent" :stroke-width="2" aria-hidden="true" />
          <div>
            <p class="font-display text-sm font-bold uppercase text-fg">No devices connected</p>
            <p class="text-xs text-fg-muted">Connect a PC below to stream local manga folders.</p>
          </div>
        </div>

        <!-- Windows Companion Module -->
        <div class="press-frame space-y-4 p-5">
          <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
            <div class="min-w-0">
              <p class="section-stamp text-accent">Desktop Companion</p>
              <p class="mt-0.5 font-display text-base font-bold uppercase text-fg">Ohara for Windows</p>
              <p class="mt-1 text-xs leading-relaxed text-fg-muted">
                Native system tray app with multi-folder streaming, live sync logs, and automatic updates.
              </p>
            </div>
            <div class="flex shrink-0 flex-wrap gap-2">
              <a href="/downloads/ohara-companion.exe" class="btn-primary">
                <Download class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
                <span>Download for Windows</span>
              </a>
              <button
                type="button"
                class="btn-secondary"
                @click="showManualPair = !showManualPair"
              >
                <span>Enter code</span>
              </button>
            </div>
          </div>

          <form
            v-if="showManualPair"
            class="flex flex-wrap items-center gap-2 border-t border-line pt-4"
            @submit.prevent="lookupPairCode(pairCodeInput)"
          >
            <input
              v-model="pairCodeInput"
              placeholder="XXXX-XXXX"
              maxlength="12"
              aria-label="Device pairing code"
              class="input-field max-w-48 font-mono text-xs uppercase tracking-widest"
            />
            <button type="submit" class="btn-primary py-2 text-xs" :disabled="pairBusy || !pairCodeInput.trim()">
              Verify code
            </button>
          </form>
        </div>

        <!-- Newly Created Token Banner -->
        <div v-if="createdDeviceToken" class="press-frame space-y-4 p-5">
          <div class="flex items-start justify-between gap-3">
            <div>
              <p class="section-stamp text-accent">New Token // Shown Once</p>
              <p class="mt-0.5 font-display text-base font-bold uppercase text-fg">
                CLI setup for “{{ createdDeviceName }}”
              </p>
            </div>
            <button
              type="button"
              class="btn-icon h-8 w-8"
              aria-label="Dismiss new device token"
              @click="createdDeviceToken = ''"
            >
              <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
            </button>
          </div>

          <div class="space-y-3">
            <div class="space-y-1">
              <span class="section-stamp block">1. Save in .env</span>
              <div class="flex gap-2">
                <input
                  :value="envSnippet"
                  readonly
                  spellcheck="false"
                  class="input-field font-mono text-xs"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0"
                  @click="copyText(envSnippet, 'env')"
                >
                  <Check v-if="copiedField === 'env'" class="h-3.5 w-3.5 text-success" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ copiedField === 'env' ? 'Copied' : 'Copy' }}</span>
                </button>
              </div>
            </div>

            <div class="space-y-1">
              <span class="section-stamp block">2. Start syncing</span>
              <div class="flex gap-2">
                <input
                  :value="cliSnippet"
                  readonly
                  spellcheck="false"
                  class="input-field font-mono text-xs"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0"
                  @click="copyText(cliSnippet, 'cmd')"
                >
                  <Check v-if="copiedField === 'cmd'" class="h-3.5 w-3.5 text-success" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ copiedField === 'cmd' ? 'Copied' : 'Copy' }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Collapsible Manual CLI & Legacy LAN Token -->
        <div class="press-card divide-y divide-line">
          <details class="group">
            <summary
              class="flex list-none items-center justify-between gap-3 px-5 py-4 font-mono text-xs font-bold uppercase tracking-wider text-fg transition-colors hover:bg-elevated/50"
            >
              <span class="flex items-center gap-2.5">
                <Terminal class="h-4 w-4 text-accent" :stroke-width="2" aria-hidden="true" />
                <span>Add device manually (CLI)</span>
              </span>
              <ChevronDown
                class="h-4 w-4 text-fg-subtle transition-transform group-open:rotate-180"
                :stroke-width="2"
                aria-hidden="true"
              />
            </summary>
            <div class="space-y-3 border-t border-line px-5 py-4">
              <p class="text-xs text-fg-muted">
                Generate a token for running <code class="font-mono text-fg">ohara sync</code> on
                Linux, macOS, or headless servers.
              </p>
              <form class="flex flex-wrap gap-2" @submit.prevent="addManualDevice">
                <input
                  v-model="newDeviceName"
                  maxlength="80"
                  required
                  aria-label="Device name"
                  placeholder="Device name"
                  class="input-field min-w-44 flex-1 font-mono"
                />
                <button type="submit" :disabled="deviceBusy" class="btn-secondary shrink-0">
                  <Plus class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                  <span>Create token</span>
                </button>
              </form>
            </div>
          </details>

          <details class="group">
            <summary
              class="flex list-none items-center justify-between gap-3 px-5 py-4 font-mono text-xs font-bold uppercase tracking-wider text-fg transition-colors hover:bg-elevated/50"
            >
              <span>Legacy LAN-only sync token</span>
              <ChevronDown
                class="h-4 w-4 text-fg-subtle transition-transform group-open:rotate-180"
                :stroke-width="2"
                aria-hidden="true"
              />
            </summary>
            <div class="space-y-3 border-t border-line px-5 py-4">
              <p class="text-xs leading-relaxed text-fg-muted">
                For standalone LAN setups that only sync reading progress without streaming through
                this server.
              </p>
              <div class="flex flex-wrap gap-2">
                <button
                  type="button"
                  :disabled="lanBusy"
                  class="btn-secondary"
                  @click="changeLANToken(false)"
                >
                  Generate LAN token
                </button>
                <button
                  type="button"
                  :disabled="lanBusy"
                  class="btn-danger-outline"
                  @click="changeLANToken(true)"
                >
                  Revoke token
                </button>
              </div>
              <p v-if="lanStatus" role="status" class="font-mono text-xs text-fg-muted">{{ lanStatus }}</p>
              <div v-if="lanToken" class="flex gap-2">
                <input
                  :value="lanToken"
                  readonly
                  spellcheck="false"
                  class="input-field font-mono text-xs"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0"
                  @click="copyText(lanToken, 'lan')"
                >
                  <Check v-if="copiedField === 'lan'" class="h-3.5 w-3.5 text-success" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{{ copiedField === 'lan' ? 'Copied' : 'Copy' }}</span>
                </button>
              </div>
            </div>
          </details>
        </div>
      </section>

      <p v-else class="press-card p-5 text-sm text-fg-muted">
        To sync your reading progress to your Ohara account, turn on server sync in sharing setup.
      </p>
    </div>
  </main>

  <dialog
    ref="lanDialog"
    aria-labelledby="lan-setup-title"
    class="press-frame m-auto max-h-[90dvh] w-[calc(100%-2rem)] max-w-xl overflow-y-auto p-0 text-fg backdrop:bg-black/70 backdrop:backdrop-blur-[2px]"
    @close="handleSetupDialogClose"
  >
    <header class="flex items-center justify-between gap-4 border-b-2 border-line-strong px-5 py-4">
      <div>
        <p class="section-stamp">Device Sync</p>
        <h2 id="lan-setup-title" class="font-display text-base font-bold uppercase text-fg">
          Connect this device
        </h2>
      </div>
      <button
        type="button"
        class="btn-icon h-8 w-8"
        aria-label="Close device setup"
        @click="lanDialog?.close()"
      >
        <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
      </button>
    </header>
    <div class="p-5">
      <LANSetupPanel
        v-if="lanDialogOpen"
        website
        @launch="launchLANCompanion"
        @updated="loadDevices"
        @open-library="openLibraryFromSetup"
      />
    </div>
  </dialog>
</template>
