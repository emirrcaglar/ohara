<script setup lang="ts">
import { computed } from 'vue'
import { ArrowDown, ArrowUp, Pause, RotateCcw, X } from 'lucide-vue-next'
import FormatStamp from '../ui/FormatStamp.vue'
import { formatFileExtension } from '../../utils/uploadFiles'

const props = defineProps<{
  name: string
  progress: number
  sizeInfo?: string
  status: 'queued' | 'active' | 'complete' | 'paused' | 'failed' | 'exists'
  finalizing?: boolean
  eta?: string
  speed?: string
  errorMessage?: string
  storagePath?: string
  canMoveUp?: boolean
  canMoveDown?: boolean
  needsFile?: boolean
  hasHandle?: boolean
  canResume?: boolean
  isDevice?: boolean
}>()

defineEmits<{
  cancel: []
  dismiss: []
  selectFile: []
  moveUp: []
  moveDown: []
  pause: []
  resume: []
}>()

const barClass = computed(() => {
  if (props.status === 'complete') return 'bg-success'
  if (props.status === 'failed') return 'bg-danger'
  if (props.status === 'paused') return 'bg-fg-subtle'
  return 'bg-accent'
})

const leftStatusText = computed(() => {
  if (props.finalizing) return props.eta || 'Indexing into library…'
  if (props.status === 'active') {
    if (!props.eta || props.eta === '--') return `${props.progress}%`
    if (props.eta === 'Uploading from device') return `${props.eta} · ${props.progress}%`
    return `${props.progress}% · ETA ${props.eta}`
  }
  return props.eta || ''
})
</script>

<template>
  <div
    class="space-y-2 rounded-[2px] border border-line-strong bg-elevated p-3"
    :class="{ 'opacity-75': status === 'complete' || status === 'exists' }"
  >
    <div class="flex items-start justify-between gap-2">
      <div class="min-w-0 flex-1 space-y-1">
        <div class="flex items-center gap-2">
          <FormatStamp :format="formatFileExtension(name)" />
          <p class="truncate font-mono text-xs font-bold text-fg" :title="name">{{ name }}</p>
        </div>
        <p v-if="status === 'exists'" class="font-mono text-[10px] uppercase text-fg-muted">
          Already in library
        </p>
        <p v-else-if="status === 'complete'" class="font-mono text-[10px] font-bold uppercase text-success">
          Added to library
        </p>
        <p v-else-if="status === 'failed'" class="font-mono text-[10px] font-bold uppercase text-danger">
          Failed<span v-if="sizeInfo" class="font-normal text-fg-muted"> · {{ sizeInfo }}</span>
        </p>
        <p v-else-if="sizeInfo" class="font-mono text-[10px] text-fg-muted tabular-nums">
          {{ sizeInfo }}
        </p>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <button
          v-if="needsFile && hasHandle && status !== 'complete' && status !== 'exists'"
          class="btn-secondary h-7 px-2 text-[10px]"
          type="button"
          @click="$emit('resume')"
        >
          Resume
        </button>
        <button
          v-else-if="needsFile && status !== 'complete' && status !== 'exists'"
          class="btn-secondary h-7 px-2 text-[10px]"
          type="button"
          @click="$emit('selectFile')"
        >
          Select file
        </button>
        <button
          v-else-if="canResume"
          class="btn-secondary h-7 gap-1 px-2 text-[10px]"
          type="button"
          @click="$emit('resume')"
        >
          <RotateCcw v-if="status === 'failed'" class="h-3 w-3" :stroke-width="2.2" aria-hidden="true" />
          <span>{{ status === 'queued' ? 'Upload' : status === 'failed' ? 'Retry' : 'Resume' }}</span>
        </button>
        <button
          v-else-if="!(isDevice && status === 'queued') && (status === 'active' || status === 'queued')"
          class="btn-icon h-7 w-7"
          type="button"
          aria-label="Pause upload"
          title="Pause"
          @click="$emit('pause')"
        >
          <Pause class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
        <button
          v-if="canMoveUp || canMoveDown"
          class="btn-icon h-7 w-7"
          type="button"
          aria-label="Move transfer up"
          title="Move up"
          :disabled="!canMoveUp"
          @click="$emit('moveUp')"
        >
          <ArrowUp class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
        <button
          v-if="canMoveUp || canMoveDown"
          class="btn-icon h-7 w-7"
          type="button"
          aria-label="Move transfer down"
          title="Move down"
          :disabled="!canMoveDown"
          @click="$emit('moveDown')"
        >
          <ArrowDown class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
        <button
          v-if="status === 'complete' || status === 'exists'"
          class="btn-icon h-7 w-7"
          type="button"
          aria-label="Dismiss transfer"
          title="Dismiss"
          @click="$emit('dismiss')"
        >
          <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
        <button
          v-else
          class="btn-icon h-7 w-7 hover:text-danger"
          type="button"
          aria-label="Cancel transfer"
          :title="status === 'failed' ? 'Remove' : 'Cancel'"
          @click="$emit('cancel')"
        >
          <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
      </div>
    </div>

    <div v-if="status !== 'exists'" class="h-1.5 w-full overflow-hidden rounded-[1px] bg-subtle">
      <div
        class="h-full transition-[width] duration-300"
        :class="barClass"
        :style="{ width: status === 'complete' ? '100%' : `${progress}%` }"
      />
    </div>

    <p
      v-if="status === 'failed' && errorMessage"
      class="rounded-[1px] border border-danger/40 bg-danger-soft px-2 py-1.5 font-mono text-[10px] leading-snug text-danger"
    >
      {{ errorMessage }}
    </p>
    <div v-else-if="status === 'complete' && storagePath" class="truncate font-mono text-[10px] text-fg-subtle">
      {{ storagePath }}
    </div>
    <div
      v-else-if="status !== 'exists' && status !== 'complete'"
      class="flex items-center justify-between gap-2 font-mono text-[10px] text-fg-muted tabular-nums"
    >
      <span class="truncate">{{ leftStatusText }}</span>
      <span v-if="speed && speed !== '--'" class="shrink-0 font-bold text-accent">{{ speed }}</span>
    </div>
  </div>
</template>
