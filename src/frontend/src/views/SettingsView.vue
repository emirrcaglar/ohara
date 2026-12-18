<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from '../stores/preferences'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { useTheme } from '../composables/useTheme'
import { createLANToken, revokeLANToken } from '../api/lan'
import type { DeviceInfo } from '../api/devices'
import LANSetupPanel from '../components/LANSetupPanel.vue'
import {
  Check,
  Copy,
  Download,
  Laptop,
  Pencil,
  Plus,
  RefreshCw,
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
})

async function toggleRightToLeftSwipeForManga() {
  if (scrollReadingForManga.value || isLoadingPreferences.value || isSavingPreference.value) return

  isSavingPreference.value = true

  try {
    await preferencesStore.setRightToLeftSwipeForManga(!rightToLeftSwipeForManga.value)
  } catch {
    // The store rolls back optimistic state and exposes the error label.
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
    // The store rolls back optimistic state and exposes the error label.
  } finally {
    isSavingPreference.value = false
  }
}
</script>

<template>
  <main
    class="flex-1 min-h-0 overflow-y-auto bg-surface-container-lowest p-4 md:p-8 flex flex-col gap-8"
  >
    <section class="flex-1 space-y-6">
      <div class="flex justify-between items-end border-b-0">
        <div>
          <h1
            class="font-display text-4xl font-black text-on-surface tracking-tighter uppercase leading-none"
          >
            SETTINGS
          </h1>
          <p class="font-body text-secondary text-xs font-bold tracking-[0.2em] mt-2 uppercase">
            SYSTEM_CONFIGURATION
          </p>
        </div>
      </div>

      <div class="bg-surface p-4 md:p-8">
        <div class="bg-surface-container-low p-6 md:p-8 grid gap-8 md:grid-cols-[1fr_18rem]">
          <div class="space-y-3">
            <span
              class="font-body text-secondary text-[10px] font-bold uppercase tracking-[0.24em]"
            >
              INTERFACE
            </span>
            <h2 class="font-display text-2xl font-black text-on-surface uppercase tracking-tighter">
              Appearance
            </h2>
            <p class="font-body text-on-surface-variant text-sm leading-6 max-w-xl">
              Switch between the default dark terminal palette and the Kinetic Terminal Light
              design. This setting is saved locally on this device.
            </p>
          </div>

          <button
            type="button"
            class="sharp-focus w-full border border-outline-variant/35 border-l-2 bg-surface-container-high p-6 text-left transition-[background-color,border-color,transform] duration-150 hover:border-outline/60 hover:bg-surface-container-highest active:translate-y-px"
            :class="isLight ? 'border-l-primary-container' : 'border-l-outline-variant/50'"
            role="switch"
            :aria-checked="isLight"
            :aria-label="isLight ? 'Switch to dark mode' : 'Switch to light mode'"
            @click="toggleTheme"
          >
            <div class="flex h-full flex-col justify-between gap-8">
              <div class="flex items-start justify-between gap-4">
                <div>
                  <p
                    class="font-body text-[10px] font-bold text-secondary uppercase tracking-widest"
                  >
                    THEME_MODE
                  </p>
                  <p
                    class="font-display mt-2 text-lg font-black text-on-surface uppercase tracking-tighter"
                  >
                    {{ isLight ? 'Light mode' : 'Dark mode' }}
                  </p>
                </div>

                <div
                  class="relative h-7 w-13 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
                >
                  <div
                    class="h-5.5 w-5.5 transition-[transform,background-color] duration-150 ease-out"
                    :class="
                      isLight
                        ? 'translate-x-6 bg-primary-container'
                        : 'translate-x-0 bg-outline-variant/60'
                    "
                  ></div>
                </div>
              </div>

              <div class="flex items-end justify-between gap-4">
                <span
                  class="font-body text-[10px] text-on-surface-variant uppercase tracking-widest"
                >
                  {{ isLight ? 'KINETIC_TERMINAL_LIGHT' : 'TERMINAL_DARK' }}
                </span>
                <span class="material-symbols-outlined text-primary-container" aria-hidden="true">
                  {{ isLight ? 'light_mode' : 'dark_mode' }}
                </span>
              </div>
            </div>
          </button>
        </div>
      </div>

      <div class="bg-surface p-4 md:p-8">
        <div class="bg-surface-container-low p-6 md:p-8 grid gap-8 md:grid-cols-[1fr_18rem]">
          <div class="space-y-3">
            <span
              class="font-body text-secondary text-[10px] font-bold uppercase tracking-[0.24em]"
            >
              READER_BEHAVIOR
            </span>
            <h2 class="font-display text-2xl font-black text-on-surface uppercase tracking-tighter">
              Manga controls
            </h2>
            <p class="font-body text-on-surface-variant text-sm leading-6 max-w-xl">
              Configure directional gestures for manga reading flows. This preference is saved to
              your authenticated user profile.
            </p>
            <div
              v-if="preferenceError"
              class="inline-flex bg-secondary-container/10 px-3 py-2 font-body text-[10px] font-bold text-secondary-container uppercase tracking-widest"
            >
              {{ preferenceError }}
            </div>
          </div>

          <div class="space-y-4">
            <button
              type="button"
              class="sharp-focus w-full border border-outline-variant/35 border-l-2 bg-surface-container-high p-6 text-left transition-[background-color,border-color,transform] duration-150 enabled:hover:border-outline/60 enabled:hover:bg-surface-container-highest enabled:active:translate-y-px disabled:opacity-45"
              :class="
                scrollReadingForManga ? 'border-l-primary-container' : 'border-l-outline-variant/50'
              "
              role="switch"
              :aria-checked="scrollReadingForManga"
              aria-label="Scroll reading for manga"
              :disabled="isLoadingPreferences || isSavingPreference"
              @click="toggleScrollReadingForManga"
            >
              <div class="flex h-full flex-col justify-between gap-8">
                <div class="flex items-start justify-between gap-4">
                  <div>
                    <p
                      class="font-body text-[10px] font-bold text-secondary uppercase tracking-widest"
                    >
                      READING_MODE
                    </p>
                    <p
                      class="font-display mt-2 text-lg font-black text-on-surface uppercase tracking-tighter"
                    >
                      Scroll reading for manga
                    </p>
                  </div>

                  <div
                    class="relative h-7 w-13 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
                  >
                    <div
                      class="h-5.5 w-5.5 transition-[transform,background-color] duration-150 ease-out"
                      :class="
                        scrollReadingForManga
                          ? 'translate-x-6 bg-primary-container'
                          : 'translate-x-0 bg-outline-variant/60'
                      "
                    ></div>
                  </div>
                </div>

                <div class="flex items-end justify-between gap-4">
                  <span
                    class="font-body text-[10px] text-on-surface-variant uppercase tracking-widest"
                  >
                    {{
                      isLoadingPreferences
                        ? 'LOADING'
                        : isSavingPreference
                          ? 'SYNCING'
                          : scrollReadingForManga
                            ? 'SCROLL'
                            : 'SWIPE'
                    }}
                  </span>
                  <span class="material-symbols-outlined text-primary-container" aria-hidden="true">
                    {{ scrollReadingForManga ? 'vertical_align_bottom' : 'swipe' }}
                  </span>
                </div>
              </div>
            </button>

            <button
              type="button"
              class="sharp-focus w-full border border-outline-variant/35 border-l-2 bg-surface-container-high p-6 text-left transition-[background-color,border-color,transform] duration-150 enabled:hover:border-outline/60 enabled:hover:bg-surface-container-highest enabled:active:translate-y-px disabled:opacity-45"
              :class="
                rightToLeftSwipeForManga && !scrollReadingForManga
                  ? 'border-l-primary-container'
                  : 'border-l-outline-variant/50'
              "
              role="switch"
              :aria-checked="rightToLeftSwipeForManga"
              aria-label="Right to left swipe for manga"
              :disabled="scrollReadingForManga || isLoadingPreferences || isSavingPreference"
              @click="toggleRightToLeftSwipeForManga"
            >
              <div class="flex h-full flex-col justify-between gap-8">
                <div class="flex items-start justify-between gap-4">
                  <div>
                    <p
                      class="font-body text-[10px] font-bold text-secondary uppercase tracking-widest"
                    >
                      SWIPE_DIRECTION
                    </p>
                    <p
                      class="font-display mt-2 text-lg font-black text-on-surface uppercase tracking-tighter"
                    >
                      Right to left swipe for manga
                    </p>
                  </div>

                  <div
                    class="relative h-7 w-13 shrink-0 border border-outline-variant/45 bg-surface-container-lowest p-0.5"
                  >
                    <div
                      class="h-5.5 w-5.5 transition-[transform,background-color] duration-150 ease-out"
                      :class="
                        rightToLeftSwipeForManga
                          ? 'translate-x-6 bg-primary-container'
                          : 'translate-x-0 bg-outline-variant/60'
                      "
                    ></div>
                  </div>
                </div>

                <div class="flex items-end justify-between gap-4">
                  <span
                    class="font-body text-[10px] text-on-surface-variant uppercase tracking-widest"
                  >
                    {{
                      isLoadingPreferences
                        ? 'LOADING'
                        : isSavingPreference
                          ? 'SYNCING'
                          : rightToLeftSwipeForManga
                            ? 'ENABLED'
                            : 'DISABLED'
                    }}
                  </span>
                  <span class="material-symbols-outlined text-primary-container" aria-hidden="true">
                    {{ rightToLeftSwipeForManga ? 'swipe_left' : 'swipe' }}
                  </span>
                </div>
              </div>
            </button>
          </div>
        </div>
      </div>

      <section
        v-if="!auth.user?.lan"
        id="pc-library"
        ref="pcLibrary"
        class="bg-surface p-4 md:p-8"
      >
        <div class="space-y-8 bg-surface-container-low p-6 md:p-8">
          <div class="flex flex-wrap items-start justify-between gap-4">
            <div class="space-y-3">
              <span
                class="font-body text-secondary text-[10px] font-bold uppercase tracking-[0.24em]"
              >
                DEVICE_SYNC
              </span>
              <h2
                class="font-display text-2xl font-black text-on-surface uppercase tracking-tighter"
              >
                Connected devices
              </h2>
              <p class="font-body text-on-surface-variant text-sm leading-6 max-w-2xl">
                Share local manga folders from your devices through
                <span class="border border-outline-variant/35 bg-surface-container-high px-1.5 py-0.5 font-mono text-xs text-on-surface">{{
                  originHost
                }}</span
                >. Files stay on each device and stream while it’s online.
              </p>
            </div>

            <div class="flex items-center gap-2">
              <div
                class="flex items-center gap-2.5 border border-outline-variant/35 bg-surface-container-high px-3.5 py-2"
              >
                <span
                  class="h-2 w-2 shrink-0"
                  :class="
                    onlineCount > 0
                      ? 'bg-primary-container shadow-[0_0_8px_var(--color-primary-container)]'
                      : 'bg-outline-variant/60'
                  "
                  aria-hidden="true"
                />
                <span class="font-mono text-[11px] font-bold uppercase tracking-widest text-on-surface tabular-nums">
                  {{ onlineCount }} / {{ devices.length }} ONLINE
                </span>
              </div>
              <button
                type="button"
                class="btn-icon h-9 w-9"
                aria-label="Refresh connected devices"
                :disabled="devicesLoading"
                @click="loadDevices"
              >
                <RefreshCw
                  class="h-4 w-4"
                  :class="devicesLoading ? 'animate-spin text-primary' : ''"
                  aria-hidden="true"
                />
              </button>
            </div>
          </div>

          <p
            v-if="devicesError"
            role="alert"
            class="border-l-4 border-error bg-error-container px-4 py-3 text-sm text-on-error-container"
          >
            {{ devicesError }}
          </p>

          <div v-if="devices.length > 0" class="space-y-3">
            <p class="font-body text-[10px] font-bold uppercase tracking-[0.2em] text-secondary">
              REGISTERED_DEVICES
            </p>
            <div class="grid gap-3 md:grid-cols-2">
              <article
                v-for="device in devices"
                :key="device.id"
                class="flex flex-col justify-between gap-4 border border-outline-variant/35 border-l-2 bg-surface-container-high p-5 transition-colors"
                :class="
                  device.online ? 'border-l-primary-container' : 'border-l-outline-variant/50'
                "
              >
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0 flex-1 space-y-2">
                    <div class="flex items-center gap-2">
                      <span
                        class="h-2 w-2 shrink-0"
                        :class="
                          device.online
                            ? 'bg-primary-container shadow-[0_0_8px_var(--color-primary-container)]'
                            : 'bg-outline-variant/60'
                        "
                        aria-hidden="true"
                      />
                      <span
                        class="font-mono text-[10px] font-bold uppercase tracking-widest"
                        :class="device.online ? 'text-primary' : 'text-on-surface-variant'"
                      >
                        {{ device.online ? 'ONLINE · SERVING' : 'OFFLINE' }}
                      </span>
                    </div>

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
                        class="sharp-focus min-w-0 flex-1 border border-outline-variant/45 bg-surface-container-lowest px-2.5 py-1.5 text-sm font-bold text-on-surface"
                        @keydown.escape="renamingDeviceId = null"
                      />
                      <button
                        type="submit"
                        class="btn-primary px-3 py-1.5 text-[10px] font-bold uppercase tracking-wider"
                        :disabled="deviceBusy"
                      >
                        Save
                      </button>
                      <button
                        type="button"
                        class="btn-ghost px-2.5 py-1.5 text-[10px] font-bold uppercase tracking-wider"
                        @click="renamingDeviceId = null"
                      >
                        Cancel
                      </button>
                    </form>
                    <h3
                      v-else
                      class="font-display truncate text-lg font-black uppercase tracking-tight text-on-surface"
                      :title="device.name"
                    >
                      {{ device.name }}
                    </h3>
                  </div>

                  <div class="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      class="btn-icon h-8 w-8"
                      :aria-label="`Rename ${device.name}`"
                      :disabled="deviceBusy"
                      @click="startRenameDevice(device)"
                    >
                      <Pencil class="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      class="btn-icon h-8 w-8 hover:text-error"
                      :aria-label="`Remove ${device.name}`"
                      :disabled="deviceBusy"
                      @click="requestRemoveDevice(device)"
                    >
                      <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                  </div>
                </div>

                <div
                  v-if="confirmingDeleteId === device.id"
                  class="flex flex-wrap items-center justify-between gap-2 border border-error/40 bg-error-container/25 px-3 py-2.5"
                >
                  <span class="text-xs font-medium text-on-surface">
                    Remove device &amp; revoke token?
                  </span>
                  <div class="flex items-center gap-2">
                    <button
                      type="button"
                      class="btn-danger px-3 py-1 text-[10px] font-bold uppercase tracking-wider"
                      :disabled="deviceBusy"
                      @click="confirmRemoveDevice(device)"
                    >
                      Remove
                    </button>
                    <button
                      type="button"
                      class="btn-ghost px-2.5 py-1 text-[10px] font-bold uppercase tracking-wider"
                      @click="confirmingDeleteId = null"
                    >
                      Cancel
                    </button>
                  </div>
                </div>

                <div
                  class="flex flex-wrap items-center justify-between gap-2 border-t border-outline-variant/20 pt-3 font-mono text-[11px] text-on-surface-variant"
                >
                  <span class="font-bold text-on-surface tabular-nums">
                    {{ device.chapterCount.toLocaleString() }}
                    {{ device.chapterCount === 1 ? 'CHAPTER' : 'CHAPTERS' }}
                  </span>
                  <span>
                    {{
                      device.online
                        ? 'Live tunnel active'
                        : `Last seen ${formatLastSeen(device.lastSeenAt)}`
                    }}
                  </span>
                </div>
              </article>
            </div>
          </div>

          <div
            v-else-if="!devicesLoading"
            class="flex flex-wrap items-center justify-between gap-4 border border-dashed border-outline-variant/45 bg-surface-container p-6"
          >
            <div class="flex items-center gap-4">
              <Laptop class="h-6 w-6 shrink-0 text-primary" aria-hidden="true" />
              <div>
                <p class="font-display text-sm font-black uppercase tracking-tight text-on-surface">
                  No devices connected yet
                </p>
                <p class="mt-0.5 text-xs text-on-surface-variant">
                  Hook up a device below to read its manga folders from anywhere.
                </p>
              </div>
            </div>
          </div>

          <div class="grid gap-4 lg:grid-cols-2">
            <div
              class="flex flex-col justify-between gap-5 border border-outline-variant/35 bg-surface-container p-6"
            >
              <div class="space-y-2">
                <p
                  class="flex items-center gap-2 font-body text-[10px] font-bold uppercase tracking-[0.2em] text-secondary"
                >
                  <Laptop class="h-3.5 w-3.5" aria-hidden="true" />
                  WINDOWS_COMPANION
                </p>
                <h3 class="font-display text-lg font-black uppercase tracking-tight text-on-surface">
                  One-click Windows setup
                </h3>
                <p class="text-xs leading-5 text-on-surface-variant">
                  Run the companion on the PC with your manga folder. On first use, download and
                  launch it once to register the browser link, then click
                  <strong class="text-on-surface">Connect this PC</strong>.
                </p>
              </div>
              <div class="flex flex-wrap gap-2.5">
                <a
                  href="ohara-lan://setup"
                  class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
                  @click="openLANSetup"
                >
                  Connect this PC
                </a>
                <a
                  href="/downloads/ohara-lan.exe"
                  class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
                >
                  <Download class="h-3.5 w-3.5" aria-hidden="true" />
                  Download for Windows
                </a>
              </div>
            </div>

            <div
              class="flex flex-col justify-between gap-5 border border-outline-variant/35 bg-surface-container p-6"
            >
              <div class="space-y-2">
                <p
                  class="flex items-center gap-2 font-body text-[10px] font-bold uppercase tracking-[0.2em] text-secondary"
                >
                  <Terminal class="h-3.5 w-3.5" aria-hidden="true" />
                  CLI_AND_HEADLESS
                </p>
                <h3 class="font-display text-lg font-black uppercase tracking-tight text-on-surface">
                  Add device manually
                </h3>
                <p class="text-xs leading-5 text-on-surface-variant">
                  Generate a device token for running
                  <code class="font-mono text-on-surface">ohara sync</code> from a terminal on
                  Linux, macOS, or Windows.
                </p>
              </div>

              <form class="flex flex-wrap gap-2" @submit.prevent="addManualDevice">
                <input
                  v-model="newDeviceName"
                  maxlength="80"
                  required
                  aria-label="Device name"
                  placeholder="Device name"
                  class="sharp-focus min-w-40 flex-1 border border-outline-variant/35 bg-surface-container-lowest px-3 py-2.5 text-sm text-on-surface placeholder:text-on-surface-variant/60"
                />
                <button
                  type="submit"
                  :disabled="deviceBusy"
                  class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
                >
                  <Plus class="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                  Create token
                </button>
              </form>
            </div>
          </div>

          <div
            v-if="createdDeviceToken"
            class="space-y-4 border border-outline-variant/45 border-l-4 border-l-primary-container bg-surface-container-lowest p-5"
          >
            <div class="flex items-start justify-between gap-3">
              <div>
                <p class="font-mono text-[10px] font-bold uppercase tracking-widest text-primary">
                  NEW_DEVICE_TOKEN · SHOWN_ONCE
                </p>
                <p class="mt-1 text-sm font-bold text-on-surface">
                  Setup instructions for “{{ createdDeviceName }}”
                </p>
              </div>
              <button
                type="button"
                class="btn-icon h-8 w-8"
                aria-label="Dismiss new device token"
                @click="createdDeviceToken = ''"
              >
                <X class="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </div>

            <div class="grid gap-3 md:grid-cols-2">
              <div class="space-y-1.5">
                <span class="block font-mono text-[10px] font-bold uppercase tracking-widest text-on-surface-variant">
                  1. Save in .env
                </span>
                <div class="flex gap-1.5">
                  <input
                    :value="envSnippet"
                    readonly
                    spellcheck="false"
                    class="sharp-focus min-w-0 flex-1 border border-outline-variant/35 bg-surface-container-low px-3 py-2 font-mono text-xs text-on-surface"
                    @focus="($event.target as HTMLInputElement).select()"
                  />
                  <button
                    type="button"
                    class="btn-secondary shrink-0 px-3 text-[10px] font-bold uppercase tracking-wider"
                    :class="copiedField === 'env' ? 'border-primary-container text-primary' : ''"
                    @click="copyText(envSnippet, 'env')"
                  >
                    <Check v-if="copiedField === 'env'" class="h-3.5 w-3.5" aria-hidden="true" />
                    <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                    {{ copiedField === 'env' ? 'Copied' : 'Copy' }}
                  </button>
                </div>
              </div>

              <div class="space-y-1.5">
                <span class="block font-mono text-[10px] font-bold uppercase tracking-widest text-on-surface-variant">
                  2. Start syncing
                </span>
                <div class="flex gap-1.5">
                  <input
                    :value="cliSnippet"
                    readonly
                    spellcheck="false"
                    class="sharp-focus min-w-0 flex-1 border border-outline-variant/35 bg-surface-container-low px-3 py-2 font-mono text-xs text-on-surface"
                    @focus="($event.target as HTMLInputElement).select()"
                  />
                  <button
                    type="button"
                    class="btn-secondary shrink-0 px-3 text-[10px] font-bold uppercase tracking-wider"
                    :class="copiedField === 'cmd' ? 'border-primary-container text-primary' : ''"
                    @click="copyText(cliSnippet, 'cmd')"
                  >
                    <Check v-if="copiedField === 'cmd'" class="h-3.5 w-3.5" aria-hidden="true" />
                    <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                    {{ copiedField === 'cmd' ? 'Copied' : 'Copy' }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <details class="border border-outline-variant/25 bg-surface-container/60 p-4 text-sm">
            <summary
              class="cursor-pointer font-mono text-[11px] font-bold uppercase tracking-widest text-on-surface-variant transition-colors hover:text-primary"
            >
              Legacy LAN-only reading sync token
            </summary>
            <div class="mt-4 space-y-3">
              <p class="text-xs leading-5 text-on-surface-variant">
                For standalone LAN setups that only sync reading progress and don’t stream chapters
                through this server. Creating or revoking this token invalidates the previous one.
              </p>
              <div class="flex flex-wrap gap-2.5">
                <button
                  type="button"
                  :disabled="lanBusy"
                  class="btn-secondary px-4 py-2 text-xs font-bold uppercase tracking-wider"
                  @click="changeLANToken(false)"
                >
                  Generate LAN token
                </button>
                <button
                  type="button"
                  :disabled="lanBusy"
                  class="btn-danger-outline px-4 py-2 text-xs font-bold uppercase tracking-wider"
                  @click="changeLANToken(true)"
                >
                  Revoke LAN token
                </button>
              </div>
              <p v-if="lanStatus" role="status" class="text-xs text-on-surface-variant">
                {{ lanStatus }}
              </p>
              <div v-if="lanToken" class="flex gap-1.5">
                <input
                  :value="lanToken"
                  readonly
                  spellcheck="false"
                  class="sharp-focus min-w-0 flex-1 border border-outline-variant/35 bg-surface-container-lowest px-3 py-2 font-mono text-xs text-on-surface"
                  @focus="($event.target as HTMLInputElement).select()"
                />
                <button
                  type="button"
                  class="btn-secondary shrink-0 px-3 text-[10px] font-bold uppercase tracking-wider"
                  :class="copiedField === 'lan' ? 'border-primary-container text-primary' : ''"
                  @click="copyText(lanToken, 'lan')"
                >
                  <Check v-if="copiedField === 'lan'" class="h-3.5 w-3.5" aria-hidden="true" />
                  <Copy v-else class="h-3.5 w-3.5" aria-hidden="true" />
                  {{ copiedField === 'lan' ? 'Copied' : 'Copy' }}
                </button>
              </div>
            </div>
          </details>
        </div>
      </section>
      <p v-else class="text-sm text-on-surface-variant">
        To sync your reading progress to your Ohara account, turn on server sync in sharing setup.
      </p>
    </section>
  </main>
  <dialog
    ref="lanDialog"
    aria-labelledby="lan-setup-title"
    class="m-auto max-h-[90dvh] w-[calc(100%_-_2rem)] max-w-xl overflow-y-auto border border-outline-variant border-l-4 border-l-primary-container bg-surface p-0 text-on-surface shadow-xl backdrop:bg-background/80"
    @close="handleSetupDialogClose"
  >
    <header
      class="flex items-start justify-between gap-4 border-b border-outline-variant/40 bg-surface-container-low p-5"
    >
      <div>
        <p class="mb-1 font-mono text-[10px] font-bold uppercase tracking-[0.24em] text-secondary">
          DEVICE_SYNC
        </p>
        <h2 id="lan-setup-title" class="font-display text-2xl font-black uppercase tracking-tight">
          Connect this device
        </h2>
      </div>
      <button
        type="button"
        class="btn-icon h-9 w-9"
        aria-label="Close device setup"
        @click="lanDialog?.close()"
      >
        <X class="h-4 w-4" aria-hidden="true" />
      </button>
    </header>
    <div class="space-y-4 p-5">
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

<style scoped>
.font-display {
  font-family: 'Space Grotesk', sans-serif;
}
.font-body {
  font-family: 'Space Grotesk', sans-serif;
}
</style>
