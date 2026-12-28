<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ArrowUpDown, Pause, Play, RotateCcw, Trash2, X } from 'lucide-vue-next'
import TransferItem from '../uploads/TransferItem.vue'
import type { TransferSortMode, useUploadStore } from '../../stores/upload'
import { selectUploadFiles, uploadAccept } from '../../utils/uploadFiles'

const SORT_LABELS: Record<TransferSortMode, string> = {
  queue: 'Queue',
  'name-asc': 'Name A–Z',
  'name-desc': 'Name Z–A',
  'size-desc': 'Size',
}

const props = defineProps<{
  uploadStore: ReturnType<typeof useUploadStore>
}>()

const emit = defineEmits<{
  close: []
}>()

const fileInput = ref<HTMLInputElement | null>(null)
const remainingCount = computed(
  () => props.uploadStore.activeCount + props.uploadStore.queuedCount,
)
const sortLabel = computed(() => SORT_LABELS[props.uploadStore.sortMode])

async function selectFiles() {
  const files = await selectUploadFiles(() => fileInput.value?.click())
  if (files.length) await props.uploadStore.reselectTransfers(files)
}

async function inputChanged(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (files.length) await props.uploadStore.reselectTransfers(files)
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.stopPropagation()
    emit('close')
  }
}

onMounted(() => window.addEventListener('keydown', handleKeydown, true))
onBeforeUnmount(() => window.removeEventListener('keydown', handleKeydown, true))
</script>

<template>
  <section class="fixed inset-0 z-50 flex justify-end">
    <button
      class="absolute inset-0 bg-black/65 backdrop-blur-[2px]"
      type="button"
      aria-label="Close transfers panel"
      @click="emit('close')"
    />

    <aside
      class="relative flex h-dvh w-full max-w-md flex-col border-l-2 border-line-strong bg-surface pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]"
      role="dialog"
      aria-modal="true"
      aria-label="Active transfers"
    >
      <div class="flex items-center justify-between gap-2 border-b-2 border-line-strong px-5 py-4">
        <div>
          <p class="section-stamp">Queue // I/O</p>
          <h3 class="font-display text-base font-bold uppercase text-fg">Transfers</h3>
        </div>
        <div class="flex items-center gap-1.5">
          <button
            class="btn-secondary h-8 gap-1 px-2 text-[10px]"
            type="button"
            title="Sort transfers (click to change)"
            :aria-label="`Sort transfers: ${sortLabel}`"
            @click="uploadStore.cycleSortMode()"
          >
            <ArrowUpDown class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <span>{{ sortLabel }}</span>
          </button>
          <button
            class="btn-icon h-8 w-8"
            type="button"
            aria-label="Close transfers panel"
            @click="emit('close')"
          >
            <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div
        v-if="uploadStore.visibleTransfers.length > 0"
        class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-elevated px-5 py-2.5"
      >
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            v-if="uploadStore.hasPausableTransfers"
            class="btn-secondary gap-1 px-2.5 py-1 text-[10px]"
            type="button"
            @click="uploadStore.pauseAllTransfers()"
          >
            <Pause class="h-3 w-3" :stroke-width="2.2" aria-hidden="true" />
            <span>Pause all</span>
          </button>
          <button
            v-if="uploadStore.hasResumableTransfers"
            class="btn-secondary gap-1 px-2.5 py-1 text-[10px]"
            type="button"
            @click="uploadStore.resumeAllTransfers()"
          >
            <Play class="h-3 w-3" :stroke-width="2.2" aria-hidden="true" />
            <span>Resume all</span>
          </button>
          <button
            v-if="uploadStore.hasFailedRetryable"
            class="btn-secondary gap-1 px-2.5 py-1 text-[10px]"
            type="button"
            @click="uploadStore.retryAllFailed()"
          >
            <RotateCcw class="h-3 w-3" :stroke-width="2.2" aria-hidden="true" />
            <span>Retry failed</span>
          </button>
        </div>

        <div class="flex items-center gap-1.5">
          <button
            v-if="uploadStore.hasFinishedTransfers"
            class="btn-ghost px-2.5 py-1 text-[10px]"
            type="button"
            @click="uploadStore.clearFinishedTransfers()"
          >
            Clear finished
          </button>
          <button
            class="btn-danger-outline gap-1 px-2.5 py-1 text-[10px]"
            type="button"
            aria-label="Stop and delete all transfers"
            @click="uploadStore.cancelAllTransfers()"
          >
            <Trash2 class="h-3 w-3" :stroke-width="2.2" aria-hidden="true" />
            <span>{{ uploadStore.hasPausableTransfers || uploadStore.hasResumableTransfers ? 'Stop all' : 'Delete all' }}</span>
          </button>
        </div>
      </div>

      <div
        v-if="uploadStore.visibleTransfers.some((transfer) => transfer.needsFile)"
        class="border-b border-line bg-elevated px-5 py-3"
      >
        <div class="flex items-center justify-between gap-3">
          <p class="text-xs text-fg-muted">
            Select files again to resume interrupted transfers.
          </p>
          <button class="btn-secondary shrink-0 px-2.5 py-1.5 text-xs" type="button" @click="selectFiles">
            Select files
          </button>
        </div>
      </div>

      <div class="flex-1 space-y-3 overflow-y-auto p-5">
        <input
          ref="fileInput"
          class="hidden"
          type="file"
          multiple
          :accept="uploadAccept"
          @change="inputChanged"
        />

        <p v-if="uploadStore.storageNotice" class="rounded-[2px] border border-line bg-elevated px-3 py-2 text-xs text-fg-muted">
          {{ uploadStore.storageNotice }}
        </p>
        <p
          v-if="uploadStore.loadingTransfers && uploadStore.visibleTransfers.length === 0"
          class="font-mono text-xs uppercase text-fg-muted"
        >
          Loading transfers…
        </p>
        <p
          v-else-if="uploadStore.transfersError"
          class="rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
        >
          {{ uploadStore.transfersError }}
        </p>
        <p
          v-if="!uploadStore.loadingTransfers && uploadStore.visibleTransfers.length === 0"
          class="py-10 text-center font-mono text-xs uppercase tracking-wider text-fg-subtle"
        >
          No active transfers
        </p>

        <TransferItem
          v-for="transfer in uploadStore.visibleTransfers"
          :key="transfer.id"
          :name="transfer.name"
          :progress="transfer.progress"
          :sizeInfo="transfer.sizeInfo"
          :status="transfer.status"
          :finalizing="transfer.finalizing"
          :eta="transfer.eta"
          :speed="transfer.speed"
          :errorMessage="transfer.errorMessage"
          :storagePath="transfer.storagePath"
          :canMoveUp="uploadStore.canMoveTransferUp(transfer.id)"
          :canMoveDown="uploadStore.canMoveTransferDown(transfer.id)"
          :needsFile="transfer.needsFile"
          :hasHandle="transfer.hasHandle"
          :canResume="transfer.canResume"
          :isDevice="transfer.isDevice"
          @pause="uploadStore.pauseTransfer(transfer.id)"
          @resume="uploadStore.retryTransfer(transfer.id)"
          @select-file="selectFiles"
          @dismiss="uploadStore.dismissTransfer(transfer.id)"
          @cancel="uploadStore.cancelTransfer(transfer.id)"
          @moveUp="uploadStore.moveTransferUp(transfer.id)"
          @moveDown="uploadStore.moveTransferDown(transfer.id)"
        />
      </div>

      <div class="border-t-2 border-line-strong bg-elevated px-5 py-3.5">
        <div class="grid grid-cols-2 gap-4">
          <div>
            <p class="section-stamp">Bandwidth</p>
            <p class="mt-0.5 font-mono text-sm font-bold text-accent tabular-nums">
              {{ uploadStore.totalBandwidth }}
            </p>
          </div>
          <div>
            <p class="section-stamp">Remaining</p>
            <p class="mt-0.5 font-mono text-sm font-bold text-fg tabular-nums">
              {{ remainingCount }}
            </p>
          </div>
        </div>
      </div>
    </aside>
  </section>
</template>
