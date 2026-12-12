<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted } from 'vue'
import { useAuthStore } from '../stores/auth'
import { useRouter } from 'vue-router'
import { getUserPfpUrl, normalizePfpIndex, USER_PFP_OPTIONS } from '../utils/userPfp'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const authStore = useAuthStore()
const router = useRouter()

const currentTime = ref('')
const showPasswordModal = ref(false)
const showPfpSelector = ref(false)
const selectedPfp = ref(0)
const pfpError = ref('')
const isUpdatingPfp = ref(false)
const currentPfpUrl = computed(() => getUserPfpUrl(authStore.user?.pfp))
const currentPassword = ref('')
const newPassword = ref('')
const confirmNewPassword = ref('')
const passwordError = ref('')
const passwordSuccess = ref('')
const isChangingPassword = ref(false)
let clockInterval: ReturnType<typeof setInterval> | null = null

function updateTime() {
  const now = new Date()
  const hh = String(now.getUTCHours()).padStart(2, '0')
  const mm = String(now.getUTCMinutes()).padStart(2, '0')
  const ss = String(now.getUTCSeconds()).padStart(2, '0')
  currentTime.value = `${hh}:${mm}:${ss} UTC`
}

function resetPasswordForm() {
  currentPassword.value = ''
  newPassword.value = ''
  confirmNewPassword.value = ''
  passwordError.value = ''
  passwordSuccess.value = ''
  isChangingPassword.value = false
}

function getErrorMessage(error: unknown) {
  if (error instanceof Error) return error.message
  if (typeof error === 'object' && error && 'message' in error) {
    return String(error.message)
  }
  return 'Password update failed'
}

function openPasswordModal() {
  resetPasswordForm()
  showPasswordModal.value = true
}

function openPfpSelector() {
  pfpError.value = ''
  selectedPfp.value = normalizePfpIndex(authStore.user?.pfp)
  showPfpSelector.value = true
}

function closePfpSelector() {
  showPfpSelector.value = false
  pfpError.value = ''
}

function closeUserModal() {
  closePfpSelector()
  emit('close')
}

function closePfpSelectorFromUserModal() {
  if (showPfpSelector.value) closePfpSelector()
}

async function handlePfpSelect(pfp: number) {
  pfpError.value = ''
  selectedPfp.value = pfp
  isUpdatingPfp.value = true

  try {
    await authStore.updatePFP(pfp)
    showPfpSelector.value = false
  } catch (error: unknown) {
    pfpError.value = getErrorMessage(error).replace('Password', 'Avatar')
  } finally {
    isUpdatingPfp.value = false
  }
}

async function handlePasswordSubmit() {
  passwordError.value = ''
  passwordSuccess.value = ''

  if (!currentPassword.value || !newPassword.value || !confirmNewPassword.value) {
    passwordError.value = 'All password fields are required'
    return
  }

  if (newPassword.value !== confirmNewPassword.value) {
    passwordError.value = 'New passwords do not match'
    return
  }

  isChangingPassword.value = true
  try {
    await authStore.changePassword(currentPassword.value, newPassword.value)
    resetPasswordForm()
    passwordSuccess.value = 'Credential update accepted'
  } catch (error: unknown) {
    passwordError.value = getErrorMessage(error)
  } finally {
    isChangingPassword.value = false
  }
}

async function handleLogout() {
  await authStore.logout()
  emit('close')
  router.push('/login')
}

watch(
  () => props.open,
  (open) => {
    if (!open) {
      showPasswordModal.value = false
      showPfpSelector.value = false
      pfpError.value = ''
      isUpdatingPfp.value = false
      resetPasswordForm()
    }
  },
)

function handleGlobalKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !props.open) return
  if (showPfpSelector.value) {
    closePfpSelector()
  } else if (showPasswordModal.value) {
    showPasswordModal.value = false
  } else {
    closeUserModal()
  }
}

onMounted(() => {
  updateTime()
  clockInterval = setInterval(updateTime, 1000)
  window.addEventListener('keydown', handleGlobalKeydown)
})

onUnmounted(() => {
  if (clockInterval) clearInterval(clockInterval)
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="props.open"
      class="fixed inset-0 bg-background/80 backdrop-blur-[1px] z-60 flex flex-col-reverse items-start justify-start gap-4 overflow-y-auto p-6 md:flex-row md:items-end"
      @click.self="closeUserModal"
    >
      <div class="relative w-full max-w-72">
        <div
          v-if="showPfpSelector"
          class="absolute left-0 bottom-full z-10 w-full bg-surface-container-lowest border-2 border-primary-container border-b-0 p-4"
          @click.stop
        >
          <div class="mb-3 flex justify-between items-center"></div>

          <div class="grid grid-cols-3 gap-2 mb-4">
            <button
              v-for="option in USER_PFP_OPTIONS"
              :key="option.index"
              type="button"
              class="relative aspect-square border-2 transition-colors group overflow-hidden"
              :class="
                selectedPfp === option.index
                  ? 'border-primary-container'
                  : 'border-surface-container-high hover:border-primary-container'
              "
              :disabled="isUpdatingPfp"
              @click="handlePfpSelect(option.index)"
            >
              <img
                :alt="option.alt"
                class="w-full h-full object-cover grayscale brightness-75 group-hover:grayscale-0 group-hover:brightness-100 transition-all"
                :class="selectedPfp === option.index ? 'grayscale-0 brightness-100' : ''"
                :src="option.src"
              />
              <span
                v-if="selectedPfp === option.index"
                class="absolute bottom-1 right-1 material-symbols-outlined text-xs text-primary-container bg-background/80"
              >
                check_circle
              </span>
            </button>
          </div>

          <div
            v-if="pfpError"
            class="mb-3 bg-error-container p-2 text-[8px] font-bold uppercase tracking-widest text-on-error-container"
          >
            {{ pfpError }}
          </div>

          <div
            class="absolute -top-1 -left-1 w-4 h-4 border-t-2 border-l-2 border-primary-container"
          ></div>
          <div class="absolute -top-1 -right-1 w-2 h-2 bg-primary-container"></div>
        </div>

        <div
          class="w-full bg-surface-container-lowest border-2 border-primary-container p-6 relative"
          @click="closePfpSelectorFromUserModal"
        >
          <div class="flex items-start justify-between gap-3 mb-8">
            <div class="flex items-center gap-4 min-w-0">
              <button
                type="button"
                class="sharp-focus relative w-14 h-14 bg-surface-container-high border border-outline-variant flex items-center justify-center shrink-0 overflow-hidden group transition-colors hover:border-primary-container"
                aria-label="Change avatar"
                @click.stop="openPfpSelector"
              >
                <img
                  v-if="currentPfpUrl"
                  :src="currentPfpUrl"
                  class="w-full h-full object-cover grayscale brightness-75 contrast-125 group-hover:grayscale-0 group-hover:brightness-100 transition-all"
                  alt="Current user avatar"
                />
                <span v-else class="material-symbols-outlined text-4xl text-primary-container"
                  >person</span
                >
                <span
                  class="absolute inset-0 hidden place-items-center bg-background/55 text-primary-container group-hover:grid"
                >
                  <span class="material-symbols-outlined text-xl" aria-hidden="true">edit</span>
                </span>
                <div class="absolute -bottom-1 -right-1 w-3 h-3 bg-primary-container"></div>
              </button>
              <div class="min-w-0">
                <div class="truncate text-lg font-black leading-none text-on-surface tracking-tighter">
                  {{ authStore.user?.username || 'GUEST' }}
                </div>
              </div>
            </div>
            <button
              type="button"
              class="btn-icon h-8 w-8 shrink-0"
              aria-label="Close user panel"
              @click="closeUserModal"
            >
              <span class="material-symbols-outlined text-base" aria-hidden="true">close</span>
            </button>
          </div>

          <div class="space-y-3 mb-8">
            <div
              class="flex justify-between text-[10px] border-b border-surface-container-high pb-1"
            >
              <span class="opacity-60 uppercase">System Time</span>
              <span class="font-mono tabular-nums">{{ currentTime }}</span>
            </div>
          </div>

          <div class="flex flex-col gap-2">
            <button
              type="button"
              class="btn-primary w-full py-3.5 text-xs font-black tracking-widest"
              @click="handleLogout"
            >
              <span class="material-symbols-outlined text-lg" aria-hidden="true">logout</span>
              <span>LOGOUT</span>
            </button>
            <button
              v-if="!authStore.user?.lan"
              type="button"
              class="sharp-focus mt-1 inline-flex w-full items-center justify-center gap-2.5 border border-secondary/70 bg-transparent py-3 text-[10px] font-bold uppercase tracking-[0.2em] text-secondary transition-[background-color,color,border-color,transform] duration-150 hover:border-secondary hover:bg-secondary hover:text-on-secondary active:translate-y-px"
              @click="openPasswordModal"
            >
              <span class="material-symbols-outlined text-sm font-bold" aria-hidden="true"
                >key</span
              >
              <span>CHANGE_PASSWORD</span>
            </button>
          </div>

          <div
            class="absolute -top-1 -left-1 w-4 h-4 border-t-2 border-l-2 border-primary-container"
          ></div>
          <div class="absolute -top-1 -right-1 w-2 h-2 bg-primary-container"></div>
          <div class="absolute bottom-0 right-0 p-1"></div>
        </div>
      </div>

      <form
        v-if="showPasswordModal"
        class="w-full max-w-80 bg-surface-container-lowest border-2 border-secondary p-6 relative"
        @submit.prevent="handlePasswordSubmit"
      >
        <div class="flex items-center justify-between gap-3 mb-6 border-b border-surface-container-high pb-4">
          <div class="flex items-center gap-3">
            <span class="material-symbols-outlined text-secondary" aria-hidden="true"
              >shield_lock</span
            >
            <div class="text-lg font-black leading-none text-on-surface tracking-tighter uppercase">
              PASSWORD_UPDATE
            </div>
          </div>
          <button
            type="button"
            class="btn-icon h-8 w-8"
            aria-label="Close password form"
            @click="showPasswordModal = false"
          >
            <span class="material-symbols-outlined text-base" aria-hidden="true">close</span>
          </button>
        </div>

        <div
          v-if="passwordError"
          class="mb-4 bg-error-container p-3 text-[10px] font-bold uppercase tracking-widest text-on-error-container"
        >
          {{ passwordError }}
        </div>
        <div
          v-if="passwordSuccess"
          class="mb-4 bg-primary-container p-3 text-[10px] font-bold uppercase tracking-widest text-on-primary-container"
        >
          {{ passwordSuccess }}
        </div>

        <div class="space-y-4 mb-8">
          <div class="space-y-1">
            <label
              class="text-[8px] text-secondary/90 uppercase font-bold tracking-[0.2em]"
              for="current-password"
            >
              OLD_PASSWORD
            </label>
            <input
              id="current-password"
              v-model="currentPassword"
              class="w-full bg-surface-container text-on-surface p-2 text-xs font-mono focus:ring-0 focus:outline-none password-field"
              name="current-password"
              placeholder="********"
              type="password"
              autocomplete="current-password"
              required
              :disabled="isChangingPassword"
            />
          </div>
          <div class="space-y-1">
            <label
              class="text-[8px] text-secondary/90 uppercase font-bold tracking-[0.2em]"
              for="new-password"
            >
              NEW_PASSWORD
            </label>
            <input
              id="new-password"
              v-model="newPassword"
              class="w-full bg-surface-container text-on-surface p-2 text-xs font-mono focus:ring-0 focus:outline-none password-field"
              name="new-password"
              placeholder="********"
              type="password"
              autocomplete="new-password"
              required
              :disabled="isChangingPassword"
            />
          </div>
          <div class="space-y-1">
            <label
              class="text-[8px] text-secondary/90 uppercase font-bold tracking-[0.2em]"
              for="confirm-new-password"
            >
              CONFIRM_NEW_PASSWORD
            </label>
            <input
              id="confirm-new-password"
              v-model="confirmNewPassword"
              class="w-full bg-surface-container text-on-surface p-2 text-xs font-mono focus:ring-0 focus:outline-none password-field"
              name="confirm-new-password"
              placeholder="********"
              type="password"
              autocomplete="new-password"
              required
              :disabled="isChangingPassword"
            />
          </div>
        </div>

        <button
          type="submit"
          class="sharp-focus inline-flex w-full items-center justify-center gap-3 border border-secondary bg-secondary py-3.5 text-xs font-black uppercase tracking-widest text-on-secondary transition-[background-color,border-color,opacity,transform] duration-150 hover:opacity-90 active:translate-y-px disabled:opacity-45"
          :disabled="isChangingPassword"
        >
          <span
            class="material-symbols-outlined text-lg font-bold"
            :class="isChangingPassword ? 'animate-spin' : ''"
            aria-hidden="true"
          >
            {{ isChangingPassword ? 'refresh' : 'sync_lock' }}
          </span>
          <span>
            {{ isChangingPassword ? 'SUBMITTING' : 'SUBMIT_CHANGES' }}
          </span>
        </button>

        <div class="absolute -top-1 -right-1 w-4 h-4 border-t-2 border-r-2 border-secondary"></div>
        <div class="absolute -bottom-1 -left-1 w-2 h-2 bg-secondary"></div>
        <div class="absolute bottom-0 right-0 p-1">
          <div class="text-[8px] opacity-50 font-mono">SEC_AUTH_MODULE_v3</div>
        </div>
      </form>
    </div>
  </Teleport>
</template>

<style scoped>
.password-field:focus {
  border-bottom: 2px solid var(--color-secondary);
}
</style>
