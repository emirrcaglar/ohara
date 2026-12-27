<script setup lang="ts">
import { ArrowDown, ArrowUp, Pause, X } from 'lucide-vue-next'

defineProps<{
  name: string
  progress: number
  sizeInfo?: string
  status: 'queued' | 'active' | 'complete' | 'paused' | 'failed' | 'exists'
  eta?: string
  speed?: string
  storagePath?: string
  canMoveUp?: boolean
  canMoveDown?: boolean
  needsFile?: boolean
  canResume?: boolean
}>()

defineEmits<{
  cancel: []
  moveUp: []
  moveDown: []
  pause: []
  resume: []
}>()
</script>

<template>
  <div
    class="space-y-2.5 rounded-[2px] border border-line-strong bg-elevated p-3"
    :class="{ 'opacity-65': status === 'complete' }"
  >
    <div class="flex items-start justify-between gap-2">
      <div class="min-w-0">
        <p class="truncate font-mono text-xs font-bold text-fg" :title="name">{{ name }}</p>
        <p v-if="status === 'exists'" class="mt-0.5 font-mono text-[10px] uppercase text-fg-muted">
          Already exists
        </p>
        <p v-else-if="status === 'complete'" class="mt-0.5 font-mono text-[10px] font-bold uppercase text-success">
          Completed
        </p>
        <p v-else-if="status === 'failed'" class="mt-0.5 font-mono text-[10px] font-bold uppercase text-danger">
          Failed
        </p>
        <p v-else-if="sizeInfo" class="mt-0.5 font-mono text-[10px] text-fg-muted tabular-nums">
          {{ sizeInfo }}
        </p>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <button
          v-if="!needsFile && canResume"
          class="btn-secondary h-7 px-2 text-[10px]"
          type="button"
          @click="$emit('resume')"
        >
          {{ status === 'queued' ? 'Upload' : status === 'failed' ? 'Retry' : 'Resume' }}
        </button>
        <button
          v-else-if="!needsFile && (status === 'active' || status === 'queued')"
          class="btn-icon h-7 w-7"
          type="button"
          aria-label="Pause upload"
          title="Pause"
          @click="$emit('pause')"
        >
          <Pause class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
        <button
          v-if="status !== 'exists'"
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
          v-if="status !== 'exists'"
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
          v-if="status !== 'complete'"
          class="btn-icon h-7 w-7 hover:text-danger"
          type="button"
          aria-label="Cancel transfer"
          title="Cancel"
          @click="$emit('cancel')"
        >
          <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
      </div>
    </div>

    <div v-if="status !== 'exists'" class="h-1.5 w-full overflow-hidden rounded-[1px] bg-subtle">
      <div
        class="h-full transition-[width] duration-300"
        :class="status === 'complete' ? 'bg-success' : 'bg-accent'"
        :style="{ width: status === 'complete' ? '100%' : `${progress}%` }"
      />
    </div>

    <div v-if="status === 'complete' && storagePath" class="truncate font-mono text-[10px] text-fg-subtle">
      {{ storagePath }}
    </div>
    <div v-else-if="status !== 'exists'" class="flex items-center justify-between gap-2 font-mono text-[10px] text-fg-muted tabular-nums">
      <span>{{ status === 'active' ? `ETA ${eta}` : eta }}</span>
      <span class="font-bold text-accent">{{ speed }}</span>
    </div>
  </div>
</template>
