<script setup lang="ts">
import { ref } from 'vue'
import { ArrowRight } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { fetchLANReaderStatus } from '../api/lan'

const props = defineProps<{ fingerprint: string; featured?: boolean }>()
const opening = ref(false)
const message = ref('')

async function openChapter() {
  opening.value = true
  message.value = ''
  try {
    const { starting, url } = await fetchLANReaderStatus()
    if (url) {
      const origin = new URL(url)
      if (!['http:', 'https:'].includes(origin.protocol) || origin.username || origin.password) {
        throw new Error('Invalid reader address')
      }
      window.location.assign(new URL(`/lan/read/${props.fingerprint}`, origin))
      return
    }
    message.value = starting
      ? 'Ohara is scanning the shared folder. Give it a moment, then try again.'
      : url === undefined
        ? 'To open chapters from Home, quit the current Ohara companion and install the latest one from PC library setup.'
        : 'This PC isn’t sharing a folder yet. Open PC library setup to start sharing.'
  } catch {
    message.value =
      'Couldn’t reach Ohara on this device. Try on the PC that has the files, and allow local network access if asked.'
  } finally {
    opening.value = false
  }
}
</script>

<template>
  <button
    type="button"
    class="group inline-flex items-center gap-2 text-xs font-bold uppercase tracking-wider disabled:opacity-50"
    :class="
      featured
        ? 'btn-primary px-6 py-3.5'
        : 'sharp-focus text-primary transition-colors hover:text-primary-container'
    "
    :disabled="opening"
    @click="openChapter"
  >
    {{ opening ? 'Opening…' : 'Read from PC' }}
    <ArrowRight
      class="h-4 w-4 shrink-0 transition-transform duration-150 group-hover:translate-x-0.5"
      aria-hidden="true"
    />
  </button>
  <p v-if="message" role="status" class="mt-2 text-xs text-on-surface-variant">
    {{ message }}
    <RouterLink to="/settings#pc-library" class="text-primary underline"
      >PC library setup</RouterLink
    >
  </p>
</template>
