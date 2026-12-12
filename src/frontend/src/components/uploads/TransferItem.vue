<script setup lang="ts">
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
  <div class="space-y-3" :class="{ 'opacity-60': status === 'complete' }">
    <div class="flex justify-between items-start">
      <div class="overflow-hidden">
        <p class="text-xs font-black truncate uppercase tracking-tight text-on-surface">
          {{ name }}
        </p>
        <p v-if="status === 'exists'" class="text-[10px] text-on-surface-variant">Already exists</p>
        <p v-else-if="status === 'complete'" class="text-[10px] text-secondary-fixed-dim font-mono">
          SUCCESS_COMPLETED
        </p>
        <p v-else-if="status === 'failed'" class="text-[10px] text-error font-mono">FAILED</p>
        <p v-else-if="sizeInfo" class="text-[10px] text-on-surface-variant font-mono">
          {{ sizeInfo }}
        </p>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <button
          v-if="!needsFile && canResume"
          class="btn-secondary h-7 px-2.5 text-[10px] font-bold uppercase tracking-wider text-primary"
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
          <span class="material-symbols-outlined text-[15px]" aria-hidden="true">pause</span>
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
          <span class="material-symbols-outlined text-[15px]" aria-hidden="true">arrow_upward</span>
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
          <span class="material-symbols-outlined text-[15px]" aria-hidden="true"
            >arrow_downward</span
          >
        </button>
        <button
          v-if="status !== 'complete'"
          class="btn-icon h-7 w-7 hover:border-error/60 hover:text-error"
          type="button"
          aria-label="Cancel transfer"
          title="Cancel"
          @click="$emit('cancel')"
        >
          <span class="material-symbols-outlined text-[15px]" aria-hidden="true">close</span>
        </button>
      </div>
    </div>

    <div v-if="status !== 'exists'" class="h-1 w-full bg-surface-container-highest">
      <div
        class="h-full transition-all duration-500 ease-out"
        :class="status === 'complete' ? 'bg-secondary-container' : 'bg-primary-container'"
        :style="{ width: status === 'complete' ? '100%' : progress + '%' }"
      ></div>
    </div>

    <div v-if="status === 'complete'" class="flex justify-end">
      <span v-if="storagePath" class="text-[9px] font-mono text-secondary-fixed-dim uppercase">
        STORED: {{ storagePath }}
      </span>
    </div>
    <div v-else-if="status !== 'exists'" class="flex justify-between items-center">
      <span class="text-[9px] font-mono text-on-surface-variant">
        {{ status === 'active' ? 'ETA' : 'STATUS' }}: {{ eta }}
      </span>
      <span class="text-[9px] font-mono text-primary">{{ speed }}</span>
    </div>
  </div>
</template>
