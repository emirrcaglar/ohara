<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from '../stores/preferences'
import { useAuthStore } from '../stores/auth'
import { useTheme } from '../composables/useTheme'
import { createLANToken, revokeLANToken } from '../api/lan'
import LANSetupPanel from '../components/LANSetupPanel.vue'
import { X } from 'lucide-vue-next'

const preferencesStore = usePreferencesStore()
const auth = useAuthStore()
const route = useRoute()
const { isLight, toggleTheme } = useTheme()
const { rightToLeftSwipeForManga, scrollReadingForManga, isLoading, error } =
  storeToRefs(preferencesStore)

const isSavingPreference = ref(false)

const preferenceError = computed(() => error.value)
const isLoadingPreferences = computed(() => isLoading.value && !preferencesStore.hasLoaded)
const lanToken = ref('')
const lanStatus = ref('')
const lanBusy = ref(false)
const lanDialog = ref<HTMLDialogElement>()
const lanDialogOpen = ref(false)
const pcLibrary = ref<HTMLElement>()

function openLANSetup() {
  lanDialogOpen.value = true
  lanDialog.value?.showModal()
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

      <div class="bg-surface p-8">
        <div class="bg-surface-container-low p-8 grid gap-8 md:grid-cols-[1fr_18rem]">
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

      <div class="bg-surface p-8">
        <div class="bg-surface-container-low p-8 grid gap-8 md:grid-cols-[1fr_18rem]">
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
        class="space-y-4 bg-surface-container-low p-6"
      >
        <h2 class="text-xl font-bold uppercase">PC library</h2>
        <p class="text-sm text-on-surface-variant">
          Read manga stored on your Windows PC, here or on another device at home. Open setup on the
          PC with the files. Your manga stays there.
        </p>
        <div class="flex flex-wrap gap-2.5">
          <a
            href="ohara-lan://setup"
            class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
            @click="openLANSetup"
          >
            Open sharing setup
          </a>
          <a
            href="/downloads/ohara-lan.exe"
            class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
          >
            Download for Windows
          </a>
        </div>
        <p class="text-sm text-on-surface-variant">
          First time? Download and run the companion once. Then click
          <strong>Open sharing setup</strong> here.
        </p>
        <details class="space-y-3 border border-outline-variant/30 bg-surface-container p-4 text-sm">
          <summary
            class="cursor-pointer text-xs font-bold uppercase tracking-wider text-on-surface transition-colors hover:text-primary"
          >
            Manage reading sync
          </summary>
          <p class="text-on-surface-variant">
            Sync is optional. Use a token to connect the PC library to this account. Creating a new
            token or revoking the current one stops sync for any PC using the old token.
          </p>
          <div class="flex flex-wrap gap-2.5">
            <button
              type="button"
              :disabled="lanBusy"
              class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
              @click="changeLANToken(false)"
            >
              Generate sync token
            </button>
            <button
              type="button"
              :disabled="lanBusy"
              class="btn-danger-outline px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
              @click="changeLANToken(true)"
            >
              Revoke token
            </button>
          </div>
          <p v-if="lanStatus" role="status" class="text-sm">{{ lanStatus }}</p>
          <label v-if="lanToken" class="block space-y-2 text-sm">
            <span>Copy this token into the reading sync field in sharing setup.</span>
            <input
              :value="lanToken"
              readonly
              spellcheck="false"
              class="w-full bg-surface-container-high p-2 font-mono"
              @focus="($event.target as HTMLInputElement).select()"
            />
          </label>
        </details>
      </section>
      <p v-else class="text-sm text-on-surface-variant">
        To sync your reading progress to your Ohara account, turn on reading sync in sharing setup.
      </p>
    </section>
  </main>
  <dialog
    ref="lanDialog"
    aria-labelledby="lan-setup-title"
    class="m-auto max-h-[90dvh] w-[calc(100%_-_2rem)] max-w-xl overflow-y-auto border border-outline-variant border-l-4 border-l-primary-container bg-surface p-0 text-on-surface shadow-xl backdrop:bg-background/80"
    @close="lanDialogOpen = false"
  >
    <header
      class="flex items-start justify-between gap-4 border-b border-outline-variant/40 bg-surface-container-low p-5"
    >
      <div>
        <p class="mb-1 text-xs font-bold uppercase tracking-widest text-secondary">PC library</p>
        <h2 id="lan-setup-title" class="text-2xl font-black uppercase tracking-tight">
          Read from this PC
        </h2>
      </div>
      <button
        type="button"
        class="btn-icon h-9 w-9"
        aria-label="Close LAN setup"
        @click="lanDialog?.close()"
      >
        <X class="h-4 w-4" aria-hidden="true" />
      </button>
    </header>
    <div class="space-y-4 p-5">
      <LANSetupPanel v-if="lanDialogOpen" website @launch="launchLANCompanion" />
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
