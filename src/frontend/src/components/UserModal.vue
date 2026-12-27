<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, KeyRound, Loader2, LogOut, Pencil, User, X } from 'lucide-vue-next'
import { useAuthStore } from '../stores/auth'
import { getUserPfpUrl, normalizePfpIndex, USER_PFP_OPTIONS } from '../utils/userPfp'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const authStore = useAuthStore()
const router = useRouter()

const showPasswordForm = ref(false)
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

function resetPasswordForm() {
  currentPassword.value = ''
  newPassword.value = ''
  confirmNewPassword.value = ''
  passwordError.value = ''
  passwordSuccess.value = ''
  isChangingPassword.value = false
}

function getErrorMessage(error: unknown, fallback = 'Update failed') {
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'object' && error && 'message' in error) {
    return String(error.message)
  }
  return fallback
}

function togglePfpSelector() {
  pfpError.value = ''
  selectedPfp.value = normalizePfpIndex(authStore.user?.pfp)
  showPfpSelector.value = !showPfpSelector.value
}

function togglePasswordForm() {
  if (showPasswordForm.value) {
    showPasswordForm.value = false
    resetPasswordForm()
  } else {
    resetPasswordForm()
    showPasswordForm.value = true
  }
}

async function handlePfpSelect(pfp: number) {
  pfpError.value = ''
  selectedPfp.value = pfp
  isUpdatingPfp.value = true

  try {
    await authStore.updatePFP(pfp)
    showPfpSelector.value = false
  } catch (error: unknown) {
    pfpError.value = getErrorMessage(error, 'Could not update avatar')
  } finally {
    isUpdatingPfp.value = false
  }
}

async function handlePasswordSubmit() {
  passwordError.value = ''
  passwordSuccess.value = ''

  if (!currentPassword.value || !newPassword.value || !confirmNewPassword.value) {
    passwordError.value = 'Please fill out all password fields.'
    return
  }

  if (newPassword.value !== confirmNewPassword.value) {
    passwordError.value = 'New passwords do not match.'
    return
  }

  isChangingPassword.value = true
  try {
    await authStore.changePassword(currentPassword.value, newPassword.value)
    resetPasswordForm()
    passwordSuccess.value = 'Password updated.'
  } catch (error: unknown) {
    passwordError.value = getErrorMessage(error, 'Could not update password')
  } finally {
    isChangingPassword.value = false
  }
}

async function handleLogout() {
  await authStore.logout()
  emit('close')
  await router.push('/login')
}

watch(
  () => props.open,
  (open) => {
    if (!open) {
      showPasswordForm.value = false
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
    showPfpSelector.value = false
  } else if (showPasswordForm.value) {
    showPasswordForm.value = false
  } else {
    emit('close')
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleGlobalKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="fade-fast">
      <div
        v-if="props.open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-[2px]"
        role="dialog"
        aria-modal="true"
        aria-label="Account"
        @click.self="emit('close')"
      >
        <div class="press-frame w-full max-w-sm p-5">
          <div class="flex items-start justify-between gap-3 border-b-2 border-line-strong pb-4">
            <div class="flex min-w-0 items-center gap-3.5">
              <button
                type="button"
                class="focus-ring group relative h-12 w-12 shrink-0 overflow-hidden rounded-[2px] border-2 border-line-strong bg-elevated transition-colors hover:border-accent"
                aria-label="Change avatar"
                @click="togglePfpSelector"
              >
                <img
                  v-if="currentPfpUrl"
                  :src="currentPfpUrl"
                  class="h-full w-full object-cover"
                  alt="Current user avatar"
                />
                <User v-else class="mx-auto h-5 w-5 text-fg-muted" :stroke-width="2" />
                <span
                  class="absolute inset-0 flex items-center justify-center bg-black/65 text-white opacity-0 transition-opacity group-hover:opacity-100"
                >
                  <Pencil class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                </span>
              </button>

              <div class="min-w-0">
                <p class="section-stamp">Operator</p>
                <p class="truncate font-display text-lg font-bold uppercase tracking-tight text-fg">
                  {{ authStore.user?.username || 'Guest' }}
                </p>
                <p class="font-mono text-[10px] uppercase tracking-wider text-fg-muted">
                  {{ authStore.user?.lan ? 'LOCAL LAN SESSION' : authStore.user?.role || 'MEMBER' }}
                </p>
              </div>
            </div>

            <button
              type="button"
              class="btn-icon h-8 w-8 shrink-0"
              aria-label="Close account modal"
              @click="emit('close')"
            >
              <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
            </button>
          </div>

          <div v-if="showPfpSelector" class="mt-4 rounded-[2px] border border-line bg-elevated p-3">
            <p class="section-stamp mb-2.5">Select avatar</p>
            <div class="grid grid-cols-3 gap-2">
              <button
                v-for="option in USER_PFP_OPTIONS"
                :key="option.index"
                type="button"
                class="focus-ring relative aspect-square overflow-hidden rounded-[2px] border-2 transition-colors"
                :class="
                  selectedPfp === option.index
                    ? 'border-accent'
                    : 'border-line hover:border-line-strong'
                "
                :disabled="isUpdatingPfp"
                @click="handlePfpSelect(option.index)"
              >
                <img :alt="option.alt" :src="option.src" class="h-full w-full object-cover" />
                <span
                  v-if="selectedPfp === option.index"
                  class="absolute bottom-1 right-1 flex h-5 w-5 items-center justify-center rounded-[2px] bg-accent text-accent-fg"
                >
                  <Check class="h-3 w-3" :stroke-width="2.5" aria-hidden="true" />
                </span>
              </button>
            </div>
            <p v-if="pfpError" class="mt-2 font-mono text-xs text-danger">{{ pfpError }}</p>
          </div>

          <form
            v-if="showPasswordForm && !authStore.user?.lan"
            class="mt-4 space-y-3 rounded-[2px] border border-line bg-elevated p-3.5"
            @submit.prevent="handlePasswordSubmit"
          >
            <p class="section-stamp">Change password</p>

            <p v-if="passwordError" class="rounded-[2px] border border-danger/40 bg-danger-soft px-2.5 py-2 text-xs text-danger">
              {{ passwordError }}
            </p>
            <p
              v-if="passwordSuccess"
              class="rounded-[2px] border border-success/40 bg-success-soft px-2.5 py-2 text-xs text-success"
            >
              {{ passwordSuccess }}
            </p>

            <div class="space-y-1">
              <label for="current-password" class="section-stamp block">Current password</label>
              <input
                id="current-password"
                v-model="currentPassword"
                class="input-field"
                type="password"
                autocomplete="current-password"
                required
                :disabled="isChangingPassword"
              />
            </div>

            <div class="space-y-1">
              <label for="new-password" class="section-stamp block">New password</label>
              <input
                id="new-password"
                v-model="newPassword"
                class="input-field"
                type="password"
                autocomplete="new-password"
                required
                :disabled="isChangingPassword"
              />
            </div>

            <div class="space-y-1">
              <label for="confirm-new-password" class="section-stamp block">Confirm password</label>
              <input
                id="confirm-new-password"
                v-model="confirmNewPassword"
                class="input-field"
                type="password"
                autocomplete="new-password"
                required
                :disabled="isChangingPassword"
              />
            </div>

            <div class="flex justify-end gap-2 pt-1">
              <button
                type="button"
                class="btn-ghost"
                :disabled="isChangingPassword"
                @click="togglePasswordForm"
              >
                Cancel
              </button>
              <button type="submit" class="btn-primary" :disabled="isChangingPassword">
                <Loader2
                  v-if="isChangingPassword"
                  class="h-3.5 w-3.5 animate-spin"
                  aria-hidden="true"
                />
                <span>{{ isChangingPassword ? 'Saving…' : 'Update' }}</span>
              </button>
            </div>
          </form>

          <div class="mt-5 flex flex-col gap-2">
            <button
              v-if="!authStore.user?.lan"
              type="button"
              class="btn-secondary w-full justify-start"
              @click="togglePasswordForm"
            >
              <KeyRound class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
              <span>{{ showPasswordForm ? 'Hide password form' : 'Change password' }}</span>
            </button>

            <button
              type="button"
              class="btn-danger-outline w-full justify-start"
              @click="handleLogout"
            >
              <LogOut class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
              <span>Sign out</span>
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
