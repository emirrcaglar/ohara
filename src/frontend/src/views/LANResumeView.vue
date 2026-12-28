<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Loader2 } from 'lucide-vue-next'
import { ApiError } from '../api/client'
import { fetchLANChapter } from '../api/lan'

const route = useRoute()
const router = useRouter()
const error = ref('')

watch(
  () => String(route.params.fingerprint),
  async (fingerprint, _, onCleanup) => {
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    error.value = ''
    try {
      const { id, page, pageCount, format } = await fetchLANChapter(fingerprint, controller.signal)
      if (controller.signal.aborted) return
      await router.replace({
        path: '/reader',
        query: { manga: id, page, total: pageCount, ...(format ? { format } : {}) },
      })
    } catch (err) {
      if (controller.signal.aborted) return
      error.value =
        err instanceof ApiError && err.status === 404
          ? 'This chapter isn’t in the folder Ohara is sharing right now.'
          : 'Ohara couldn’t open this chapter. Check that sharing is still running and reload.'
    }
  },
  { immediate: true },
)
</script>

<template>
  <section class="flex flex-1 items-center justify-center px-4 py-12">
    <div class="press-frame w-full max-w-md p-6 text-center">
      <template v-if="error">
        <p class="section-stamp mb-2 text-danger">LAN Resume // Error</p>
        <p role="alert" class="text-sm text-fg">{{ error }}</p>
        <RouterLink to="/library" class="btn-secondary mt-5">
          Browse PC library
        </RouterLink>
      </template>
      <div
        v-else
        role="status"
        class="flex items-center justify-center gap-2.5 font-mono text-xs uppercase tracking-wider text-fg-muted"
      >
        <Loader2 class="h-4 w-4 animate-spin text-accent" aria-hidden="true" />
        <span>Opening chapter…</span>
      </div>
    </div>
  </section>
</template>
