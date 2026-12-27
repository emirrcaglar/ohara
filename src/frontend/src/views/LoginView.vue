<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowRight, Loader2 } from 'lucide-vue-next'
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
    ? 'Account registered. An admin needs to approve it before you can sign in.'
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
      error.value = err instanceof Error ? err.message : 'Sign in failed'
    }
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <div
    class="dot-canvas flex min-h-dvh items-center justify-center px-4 py-10 pt-[calc(2.5rem+env(safe-area-inset-top))] pb-[calc(2.5rem+env(safe-area-inset-bottom))]"
  >
    <main class="w-full max-w-sm">
      <div class="mb-6 flex items-end justify-between border-b-2 border-line-strong pb-3">
        <div>
          <p class="section-stamp mb-1">
            {{ localLogin ? 'LOCAL PC ACCESS' : 'AUTHENTICATION' }}
          </p>
          <h1 class="font-display text-3xl font-bold uppercase tracking-tight leading-none text-fg">
            OHARA<span class="text-accent">.</span>
          </h1>
        </div>
        <span class="flex items-center gap-1.5 font-mono text-[10px] font-bold uppercase tracking-wider text-fg-muted">
          <span class="h-2 w-2 rounded-full led-accent" aria-hidden="true" />
          {{ localLogin ? 'LAN' : 'SIGN IN' }}
        </span>
      </div>

      <div class="press-frame p-6">
        <p v-if="localLogin" class="mb-4 text-xs leading-relaxed text-fg-muted">
          Use the local reader password shown in Ohara’s sharing setup.
        </p>

        <div role="status">
          <p
            v-if="notice"
            class="mb-4 rounded-[2px] border border-accent bg-accent-soft px-3 py-2.5 text-xs text-fg"
          >
            {{ notice }}
          </p>
        </div>

        <div
          v-if="error"
          role="alert"
          class="mb-4 rounded-[2px] border border-danger bg-danger-soft px-3 py-2.5 font-mono text-xs text-danger"
        >
          {{ error }}
        </div>

        <form class="space-y-4" @submit.prevent="handleSubmit">
          <div class="space-y-1.5">
            <label for="system-id" class="section-stamp block">Username</label>
            <input
              id="system-id"
              v-model="systemId"
              class="input-field font-mono"
              name="system-id"
              placeholder="username"
              type="text"
              autocomplete="username"
              required
              :disabled="isLoading"
            />
          </div>

          <div class="space-y-1.5">
            <label for="access-key" class="section-stamp block">Password</label>
            <input
              id="access-key"
              v-model="accessKey"
              class="input-field font-mono"
              name="access-key"
              placeholder="••••••••"
              type="password"
              autocomplete="current-password"
              required
              :disabled="isLoading"
            />
          </div>

          <button type="submit" :disabled="isLoading" class="btn-primary mt-2 h-10 w-full">
            <Loader2 v-if="isLoading" class="h-4 w-4 animate-spin" aria-hidden="true" />
            <span>{{ isLoading ? 'Signing in…' : 'Sign in' }}</span>
            <ArrowRight v-if="!isLoading" class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
          </button>
        </form>
      </div>

      <p v-if="!localLogin" class="mt-5 text-center font-mono text-xs text-fg-muted">
        No account yet?
        <RouterLink to="/register" class="font-bold text-accent hover:underline">
          REGISTER →
        </RouterLink>
      </p>
    </main>
  </div>
</template>
