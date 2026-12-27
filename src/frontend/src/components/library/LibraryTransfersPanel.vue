<script setup lang="ts">
import { ref } from 'vue'
import { X } from 'lucide-vue-next'
import TransferItem from '../uploads/TransferItem.vue'
import type { useUploadStore } from '../../stores/upload'
import { selectUploadFiles, uploadAccept } from '../../utils/uploadFiles'

const props = defineProps<{
  uploadStore: ReturnType<typeof useUploadStore>
}>()

const fileInput = ref<HTMLInputElement | null>(null)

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

const emit = defineEmits<{
  close: []
}>()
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
      <div class="flex items-center justify-between border-b-2 border-line-strong px-5 py-4">
        <div>
          <p class="section-stamp">Queue // I/O</p>
          <h3 class="font-display text-base font-bold uppercase text-fg">Transfers</h3>
        </div>
        <button
          class="btn-icon h-8 w-8"
          type="button"
          aria-label="Close transfers panel"
          @click="emit('close')"
        >
          <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
        </button>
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
        <p v-if="uploadStore.loadingTransfers" class="font-mono text-xs uppercase text-fg-muted">
          Loading transfers…
        </p>
        <p
          v-else-if="uploadStore.transfersError"
          class="rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
        >
          {{ uploadStore.transfersError }}
        </p>
        <p
          v-else-if="uploadStore.visibleTransfers.length === 0"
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
          :eta="transfer.eta"
          :speed="transfer.speed"
          :storagePath="transfer.storagePath"
          :canMoveUp="uploadStore.canMoveTransferUp(transfer.id)"
          :canMoveDown="uploadStore.canMoveTransferDown(transfer.id)"
          :needsFile="transfer.needsFile"
          :canResume="transfer.canResume"
          @pause="uploadStore.pauseTransfer(transfer.id)"
          @resume="uploadStore.retryTransfer(transfer.id)"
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
            <p class="section-stamp">In queue</p>
            <p class="mt-0.5 font-mono text-sm font-bold text-fg tabular-nums">
              {{ uploadStore.queuedItems.length }}
            </p>
          </div>
        </div>
      </div>
    </aside>
  </section>
</template>
