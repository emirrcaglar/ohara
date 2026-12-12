<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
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
      const { id, page, pageCount } = await fetchLANChapter(fingerprint, controller.signal)
      if (controller.signal.aborted) return
      await router.replace({ path: '/reader', query: { manga: id, page, total: pageCount } })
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
  <section class="space-y-4 p-6 md:p-12">
    <template v-if="error">
      <p role="alert">{{ error }}</p>
      <RouterLink to="/library" class="inline-block text-primary underline">
        Browse the PC library
      </RouterLink>
    </template>
    <p v-else role="status" class="text-sm text-on-surface-variant">Opening your chapter…</p>
  </section>
</template>
