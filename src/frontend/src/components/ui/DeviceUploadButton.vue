<script setup lang="ts">
import { computed } from 'vue'
import { CloudUpload, Loader2 } from 'lucide-vue-next'
import { useUploadStore } from '../../stores/upload'

const props = withDefaults(
  defineProps<{
    mangaId: number
    fingerprint?: string
    folderId?: number | null
    offline?: boolean
    label?: string
    title?: string
    variant?: 'compact' | 'secondary' | 'primary' | 'icon'
    count?: number
  }>(),
  {
    variant: 'compact',
  },
)

const emit = defineEmits<{
  openTransfers: []
  error: [message: string]
}>()

const uploadStore = useUploadStore()
const active = computed(() => uploadStore.deviceUploadFor(props.mangaId, props.fingerprint))
const isBusy = computed(() => Boolean(active.value))

async function handleClick() {
  if (isBusy.value) {
    emit('openTransfers')
    return
  }
  if (props.offline) return
  try {
    await uploadStore.uploadFromDevice(props.mangaId, props.fingerprint, props.folderId, props.title)
  } catch (err) {
    emit('error', err instanceof Error ? err.message : 'Unable to start upload from device.')
  }
}

const buttonClass = computed(() => {
  if (props.variant === 'primary') return 'btn-primary'
  if (props.variant === 'secondary') return 'btn-secondary'
  if (props.variant === 'icon') {
    return isBusy.value
      ? 'focus-ring flex h-7 items-center justify-center gap-1 rounded-[2px] border border-accent bg-accent px-1.5 font-mono text-[10px] font-bold uppercase text-accent-fg'
      : 'focus-ring flex h-7 w-7 items-center justify-center rounded-[2px] border border-line-strong bg-surface/95 text-fg transition-colors hover:border-accent hover:bg-accent hover:text-accent-fg'
  }
  return isBusy.value
    ? 'focus-ring inline-flex h-6 items-center gap-1 rounded-[2px] border border-accent bg-accent px-1.5 font-mono text-[10px] font-bold uppercase tracking-wider text-accent-fg'
    : 'focus-ring inline-flex h-6 items-center gap-1 rounded-[2px] border border-line-strong bg-elevated px-1.5 font-mono text-[10px] font-bold uppercase tracking-wider text-fg transition-colors hover:border-accent hover:bg-accent hover:text-accent-fg disabled:pointer-events-none disabled:opacity-40'
})

const textLabel = computed(() => {
  if (active.value) {
    return active.value.progress > 0 ? `${active.value.progress}%` : 'WAIT'
  }
  return props.label ?? (props.variant === 'compact' ? 'Upload' : 'Upload to server')
})
</script>

<template>
  <button
    type="button"
    :class="buttonClass"
    :disabled="offline && !isBusy"
    :title="offline ? 'Device is offline' : title || 'Upload to server'"
    :aria-label="
      isBusy
        ? `Uploading ${title || 'chapter'} (${active?.progress ?? 0}%)`
        : `Upload ${title || 'chapter'} to server`
    "
    @click.stop="handleClick"
  >
    <Loader2
      v-if="isBusy"
      class="h-3.5 w-3.5 shrink-0 animate-spin"
      :class="variant === 'compact' ? 'h-3 w-3' : ''"
      :stroke-width="2.2"
      aria-hidden="true"
    />
    <CloudUpload
      v-else
      class="h-3.5 w-3.5 shrink-0"
      :class="variant === 'compact' ? 'h-3 w-3' : ''"
      :stroke-width="2.2"
      aria-hidden="true"
    />
    <span v-if="variant !== 'icon' || isBusy" class="tabular-nums">{{ textLabel }}</span>
    <span
      v-if="count && count > 0"
      class="inline-flex h-4 min-w-4 items-center justify-center rounded-[2px] bg-accent-fg/15 px-1 font-mono text-[10px] font-bold tabular-nums"
    >
      {{ count }}
    </span>
  </button>
</template>
