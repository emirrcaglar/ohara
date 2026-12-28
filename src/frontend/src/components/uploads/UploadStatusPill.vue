<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, CheckCircle2, Loader2, Upload, X } from 'lucide-vue-next'
import type { useUploadStore } from '../../stores/upload'

const props = defineProps<{
  uploadStore: ReturnType<typeof useUploadStore>
}>()

const hasInFlight = computed(() => props.uploadStore.activeCount > 0 || props.uploadStore.queuedCount > 0)
const isVisible = computed(
  () =>
    !props.uploadStore.panelOpen &&
    (hasInFlight.value || props.uploadStore.failedCount > 0 || props.uploadStore.completedCount > 0),
)

const statusText = computed(() => {
  const { activeCount, queuedCount, failedCount, completedCount, overallProgress } = props.uploadStore
  if (hasInFlight.value) {
    const total = activeCount + queuedCount
    return total === 1
      ? `Uploading · ${overallProgress}%`
      : `Uploading ${total} files · ${overallProgress}%`
  }
  if (failedCount > 0) {
    return failedCount === 1 ? '1 upload failed' : `${failedCount} uploads failed`
  }
  if (completedCount > 0) {
    return completedCount === 1 ? '1 upload complete' : `${completedCount} uploads complete`
  }
  return 'Transfers'
})

const barClass = computed(() => {
  if (hasInFlight.value) return 'bg-accent'
  if (props.uploadStore.failedCount > 0) return 'bg-danger'
  return 'bg-success'
})

function dismiss() {
  void props.uploadStore.clearFinishedTransfers()
}
</script>

<template>
  <Transition
    enter-active-class="transition duration-150 ease-out"
    enter-from-class="translate-y-2 opacity-0"
    enter-to-class="translate-y-0 opacity-100"
    leave-active-class="transition duration-120 ease-in"
    leave-from-class="translate-y-0 opacity-100"
    leave-to-class="translate-y-2 opacity-0"
  >
    <div
      v-if="isVisible"
      class="press-frame fixed bottom-20 right-4 z-40 flex w-64 max-w-[calc(100vw-2rem)] flex-col overflow-hidden md:bottom-5 md:right-5"
      role="status"
      aria-live="polite"
    >
      <div class="flex items-center justify-between gap-2 px-3 py-2.5">
        <button
          type="button"
          class="focus-ring flex min-w-0 flex-1 items-center gap-2 text-left"
          aria-label="Open active transfers panel"
          @click="uploadStore.openPanel()"
        >
          <Loader2
            v-if="hasInFlight"
            class="h-4 w-4 shrink-0 animate-spin text-accent"
            :stroke-width="2.2"
            aria-hidden="true"
          />
          <AlertTriangle
            v-else-if="uploadStore.failedCount > 0"
            class="h-4 w-4 shrink-0 text-danger"
            :stroke-width="2.2"
            aria-hidden="true"
          />
          <CheckCircle2
            v-else-if="uploadStore.completedCount > 0"
            class="h-4 w-4 shrink-0 text-success"
            :stroke-width="2.2"
            aria-hidden="true"
          />
          <Upload v-else class="h-4 w-4 shrink-0 text-fg-muted" :stroke-width="2" aria-hidden="true" />
          <span class="truncate font-mono text-[11px] font-bold uppercase tracking-wider text-fg tabular-nums">
            {{ statusText }}
          </span>
        </button>

        <button
          v-if="!hasInFlight && uploadStore.failedCount === 0"
          type="button"
          class="btn-icon h-6 w-6 shrink-0"
          aria-label="Dismiss upload status"
          @click.stop="dismiss"
        >
          <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </button>
      </div>

      <div class="h-1 w-full bg-subtle">
        <div
          class="h-full transition-[width] duration-200"
          :class="barClass"
          :style="{ width: `${hasInFlight ? uploadStore.overallProgress : 100}%` }"
        />
      </div>
    </div>
  </Transition>
</template>
