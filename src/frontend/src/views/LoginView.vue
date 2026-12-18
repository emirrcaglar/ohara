<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ApiError } from '../api/client'
import { useAuthStore } from '../stores/auth'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const chapter = computed(() => {
  const value = route.query.chapter
  return typeof value === 'string' && /^[a-f0-9]{64}$/.test(value) ? value : ''
})
const localLogin = computed(() => Boolean(chapter.value) || route.query.local === '1')

const systemId = ref(localLogin.value ? 'reader' : '')
const accessKey = ref('')
const error = ref('')
const notice = ref(
  router.options.history.state.justRegistered === true
    ? 'You’re registered. An admin needs to approve your account before you can sign in.'
    : '',
)
const isLoading = ref(false)

async function handleSubmit() {
  error.value = ''
  notice.value = ''
  isLoading.value = true
  try {
    await authStore.login(systemId.value, accessKey.value)
    if (authStore.user?.lan && chapter.value) {
      await router.replace({ name: 'lan-resume', params: { fingerprint: chapter.value } })
    } else {
      await router.replace(authStore.user?.lan && localLogin.value ? '/library' : '/')
    }
  } catch (err: unknown) {
    if (
      err instanceof ApiError &&
      err.status === 403 &&
      err.message.trim() === 'Account pending approval'
    ) {
      notice.value = 'Still waiting on admin approval. Check back later.'
    } else {
      error.value = err instanceof Error ? err.message : 'Authentication failed'
    }
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <div
    class="bg-surface-container-lowest text-on-background min-h-dvh flex items-center justify-center p-6 pt-[calc(1.5rem+env(safe-area-inset-top))] pb-[calc(1.5rem+env(safe-area-inset-bottom))] antialiased selection:bg-secondary-container selection:text-on-secondary-container"
  >
    <main class="w-full max-w-md z-10">
      <div class="flex flex-col items-center mb-12">
        <div
          class="relative w-24 h-24 mb-6 bg-surface-container flex items-center justify-center [filter:drop-shadow(0_0_15px_rgba(255,140,0,0.3))]"
        >
          <span class="material-symbols-outlined text-5xl text-primary-container">terminal</span>
        </div>
        <h1 class="flex w-full flex-col items-center uppercase leading-none">
          <span
            class="w-full text-center text-5xl font-black tracking-[-0.07em] text-primary-container"
          >
            OHARA
          </span>
          <span
            class="mt-2 w-full translate-x-[1.075em] text-center text-lg font-bold tracking-[2.15em] text-secondary-container"
          >
            LOGIN
          </span>
        </h1>
      </div>

      <div
        class="bg-surface p-8 border-l-4 border-primary-container shadow-[20px_20px_0px_0px_rgba(28,27,27,1)]"
      >
        <div class="flex justify-between items-start mb-10">
          <div>
            <h2 class="text-xs font-bold uppercase tracking-tighter text-on-surface">
              {{ localLogin ? 'Sign in to the PC library' : 'System Authorization' }}
            </h2>
            <div class="h-[2px] w-8 bg-secondary-container mt-1"></div>
          </div>
        </div>

        <p v-if="localLogin" class="mb-8 text-sm text-on-surface-variant">
          Use the local reader password shown in Ohara’s sharing setup.
        </p>
        <div role="status">
          <p
            v-if="notice"
            class="mb-6 border-l-4 border-secondary bg-secondary-container/10 p-4 text-sm text-on-surface"
          >
            {{ notice }}
          </p>
        </div>
        <div
          v-if="error"
          role="alert"
          class="mb-6 p-4 bg-error-container text-on-error-container text-xs font-bold uppercase border-l-4 border-error"
        >
          {{ error }}
        </div>

        <form class="space-y-8" @submit.prevent="handleSubmit">
          <div class="relative group">
            <label
              class="absolute -top-3 right-0 text-[10px] font-bold uppercase tracking-widest text-secondary-container bg-surface px-1 transition-all group-focus-within:text-primary"
              for="system-id"
            >
              USERNAME
            </label>
            <div class="flex items-center bg-surface-container-highest sharp-focus transition-all">
              <span class="material-symbols-outlined px-4 text-outline opacity-50 select-none">
                terminal
              </span>
              <input
                id="system-id"
                v-model="systemId"
                class="w-full bg-transparent border-0 py-4 pr-4 text-sm font-mono text-on-surface placeholder:text-surface-variant focus:ring-0 outline-none"
                name="system-id"
                placeholder="USERNAME"
                type="text"
                required
                :disabled="isLoading"
              />
            </div>
          </div>

          <div class="relative group">
            <label
              class="absolute -top-3 right-0 text-[10px] font-bold uppercase tracking-widest text-secondary-container bg-surface px-1 transition-all group-focus-within:text-primary"
              for="access-key"
            >
              PASSWORD
            </label>
            <div class="flex items-center bg-surface-container-highest sharp-focus transition-all">
              <span class="material-symbols-outlined px-4 text-outline opacity-50 select-none">
                key
              </span>
              <input
                id="access-key"
                v-model="accessKey"
                class="w-full bg-transparent border-0 py-4 pr-4 text-sm font-mono text-on-surface placeholder:text-surface-variant focus:ring-0 outline-none"
                name="access-key"
                placeholder="••••••••••••"
                type="password"
                required
                :disabled="isLoading"
              />
            </div>
          </div>

          <div class="pt-4 flex flex-col gap-4">
            <button
              type="submit"
              :disabled="isLoading"
              class="btn-primary w-full gap-3 py-4 text-lg font-black uppercase tracking-tighter"
            >
              <template v-if="isLoading">
                AUTHENTICATING...
                <span class="material-symbols-outlined text-xl animate-spin">refresh</span>
              </template>
              <template v-else>
                LOGIN
                <span class="material-symbols-outlined text-xl">login</span>
              </template>
            </button>
            <div
              v-if="!localLogin"
              class="flex justify-between items-center text-[12px] font-bold uppercase tracking-tighter"
            >
              <RouterLink
                class="text-secondary hover:text-secondary-fixed-dim transition-colors"
                to="/register"
              >
                NEW_USER
              </RouterLink>
            </div>
          </div>
        </form>

        <div
          v-if="!localLogin"
          class="mt-12 grid grid-cols-2 gap-4 border-t-2 border-outline-variant/10 pt-8"
        >
          <div class="bg-surface-container-low p-4 flex flex-col gap-1">
            <span class="text-[8px] font-bold text-surface-variant uppercase">Server Status</span>
            <div class="flex items-center gap-2">
              <span class="w-1.5 h-1.5 bg-secondary animate-pulse"></span>
              <span class="text-[10px] font-mono text-on-surface uppercase tracking-tighter"
                >SYNC_ACTIVE</span
              >
            </div>
          </div>
          <div class="bg-surface-container-low p-4 flex flex-col gap-1">
            <span class="text-[8px] font-bold text-surface-variant uppercase">Node Location</span>
            <div class="flex items-center gap-2 text-on-surface">
              <span class="material-symbols-outlined text-[14px]">language</span>
              <span class="text-[10px] font-mono uppercase tracking-tighter">EDGE_TOKYO_09</span>
            </div>
          </div>
        </div>
      </div>
    </main>

    <div
      class="fixed top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] bg-primary-container/5 rounded-full blur-[120px] pointer-events-none z-0"
    ></div>
  </div>
</template>

<style scoped>
.sharp-focus:focus-within {
  border-bottom: 2px solid var(--color-primary-container);
}
</style>
