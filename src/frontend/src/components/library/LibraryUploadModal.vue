<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { FolderOpen, Upload, X } from 'lucide-vue-next'
import FormatStamp from '../ui/FormatStamp.vue'
import type { useUploadStore } from '../../stores/upload'
import type { Folder } from '../../types/api'
import {
  droppedUploadFiles,
  formatFileExtension,
  formatFileSize,
  selectUploadFiles,
  uploadAccept,
} from '../../utils/uploadFiles'

const props = defineProps<{
  uploadStore: ReturnType<typeof useUploadStore>
  folders: Folder[]
  defaultFolderId: number | null
  folderName: (folder: Folder) => string
}>()

const emit = defineEmits<{
  close: []
  start: []
}>()

const fileInput = ref<HTMLInputElement | null>(null)
const isDragging = ref(false)
let dragDepth = 0

const selectedFolderId = computed<string>({
  get() {
    const first = props.uploadStore.draftItems[0]
    const id = first ? first.folderId : props.defaultFolderId
    return id && id > 0 ? String(id) : ''
  },
  set(value: string) {
    const nextId = value ? Number(value) : null
    void props.uploadStore.setDraftFolder(nextId)
  },
})

const folderOptions = computed(() =>
  props.folders
    .filter((folder) => folder.id > 0)
    .map((folder) => ({ id: folder.id, label: props.folderName(folder) }))
    .sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true, sensitivity: 'base' })),
)

const uploadableDrafts = computed(() =>
  props.uploadStore.draftItems.filter((item) => item.status === 'queued'),
)
const totalBytes = computed(() => uploadableDrafts.value.reduce((sum, item) => sum + item.size, 0))
const uploadButtonLabel = computed(() => {
  const count = uploadableDrafts.value.length
  if (count === 0) return 'Upload'
  return count === 1 ? 'Upload 1 file' : `Upload ${count} files`
})

function currentDestinationId(): number | null {
  return selectedFolderId.value ? Number(selectedFolderId.value) : null
}

async function addFiles(files: File[]) {
  if (!files.length) return
  const result = await props.uploadStore.enqueue(files, currentDestinationId())
  if (result.added === 0 && result.rejected === 0 && result.reconnected > 0) {
    props.uploadStore.openPanel()
    emit('close')
  }
}

async function browseFiles() {
  const files = await selectUploadFiles(() => fileInput.value?.click())
  await addFiles(files)
}

async function onInputChange(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  await addFiles(files)
}

function hasFiles(event: DragEvent): boolean {
  return Boolean(event.dataTransfer?.types?.includes('Files'))
}

function onDragEnter(event: DragEvent) {
  if (!hasFiles(event)) return
  dragDepth++
  isDragging.value = true
}

function onDragLeave(event: DragEvent) {
  if (!hasFiles(event)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) isDragging.value = false
}

function onDragOver(event: DragEvent) {
  if (!hasFiles(event)) return
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
}

async function onDrop(event: DragEvent) {
  dragDepth = 0
  isDragging.value = false
  if (!hasFiles(event)) return
  const files = await droppedUploadFiles(event.dataTransfer)
  await addFiles(files)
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
  <Teleport to="body">
    <div
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-label="Upload files"
      @click.self="emit('close')"
    >
      <div
        class="press-frame flex max-h-[88dvh] w-full max-w-lg flex-col overflow-hidden"
        @dragenter.prevent="onDragEnter"
        @dragover.prevent="onDragOver"
        @dragleave.prevent="onDragLeave"
        @drop.prevent="onDrop"
      >
        <div class="flex items-center justify-between gap-3 border-b-2 border-line-strong px-5 py-4">
          <div>
            <p class="section-stamp">Library // Import</p>
            <h3 class="font-display text-base font-bold uppercase text-fg">Upload files</h3>
          </div>
          <button
            class="btn-icon h-8 w-8"
            type="button"
            aria-label="Close upload dialog"
            @click="emit('close')"
          >
            <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
          </button>
        </div>

        <div class="flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <!-- Destination selector -->
          <div class="space-y-1.5">
            <label for="upload-destination" class="section-stamp flex items-center gap-1.5">
              <FolderOpen class="h-3 w-3" :stroke-width="2" aria-hidden="true" />
              <span>Destination folder</span>
            </label>
            <select
              id="upload-destination"
              v-model="selectedFolderId"
              class="input-field font-mono text-xs"
            >
              <option value="">Library (root)</option>
              <option v-for="option in folderOptions" :key="option.id" :value="String(option.id)">
                {{ option.label }}
              </option>
            </select>
          </div>

          <!-- Dropzone -->
          <button
            type="button"
            class="focus-ring flex w-full flex-col items-center justify-center rounded-[2px] border-2 border-dashed px-4 text-center transition-colors"
            :class="[
              isDragging
                ? 'border-accent bg-accent-soft text-accent'
                : 'border-line-strong bg-elevated text-fg-muted hover:border-accent hover:text-fg',
              uploadStore.draftItems.length ? 'flex-row gap-2.5 py-3' : 'gap-2 py-8',
            ]"
            @click="browseFiles"
          >
            <Upload
              :class="uploadStore.draftItems.length ? 'h-4 w-4 shrink-0' : 'h-6 w-6 text-accent'"
              :stroke-width="2"
              aria-hidden="true"
            />
            <span v-if="uploadStore.draftItems.length" class="font-mono text-xs font-bold uppercase tracking-wider">
              {{ isDragging ? 'Drop to add files' : 'Drop or add more files' }}
            </span>
            <template v-else>
              <span class="font-display text-sm font-bold uppercase text-fg">
                {{ isDragging ? 'Drop files to queue' : 'Drop files or folders here' }}
              </span>
              <span class="font-mono text-[11px] text-fg-muted">
                or click to browse · CBZ, EPUB, PDF (up to 5 GB each)
              </span>
            </template>
          </button>

          <input
            ref="fileInput"
            class="hidden"
            type="file"
            multiple
            :accept="uploadAccept"
            @change="onInputChange"
          />

          <!-- Staged files -->
          <div v-if="uploadStore.draftItems.length" class="space-y-1.5">
            <div class="flex items-center justify-between">
              <p class="section-stamp">Staged files</p>
              <span class="font-mono text-[11px] font-bold text-fg-muted tabular-nums">
                {{ String(uploadStore.draftItems.length).padStart(2, '0') }} SELECTED
              </span>
            </div>

            <ul class="max-h-56 divide-y divide-line overflow-y-auto rounded-[2px] border border-line bg-elevated">
              <li
                v-for="item in uploadStore.draftItems"
                :key="item.id"
                class="flex items-center justify-between gap-2.5 px-3 py-2"
                :class="item.status === 'exists' ? 'opacity-70' : ''"
              >
                <div class="flex min-w-0 items-center gap-2">
                  <FormatStamp :format="formatFileExtension(item.name)" />
                  <div class="min-w-0">
                    <p class="truncate font-mono text-xs font-medium text-fg" :title="item.name">
                      {{ item.name }}
                    </p>
                    <p class="font-mono text-[10px] text-fg-muted tabular-nums">
                      <span>{{ formatFileSize(item.size) }}</span>
                      <span v-if="item.status === 'exists'" class="ml-1.5 font-bold uppercase text-fg-subtle">
                        · Already in library · will skip
                      </span>
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  class="btn-icon h-6 w-6 shrink-0 hover:text-danger"
                  :aria-label="`Remove ${item.name}`"
                  title="Remove"
                  @click="uploadStore.removeDraft(item.id)"
                >
                  <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                </button>
              </li>
            </ul>
          </div>

          <!-- Rejected files -->
          <div
            v-if="uploadStore.rejectedItems.length > 0"
            role="alert"
            class="space-y-1 rounded-[2px] border border-danger bg-danger-soft px-3 py-2.5 font-mono text-xs text-danger"
          >
            <p class="font-bold uppercase tracking-wider text-[10px]">
              Skipped {{ uploadStore.rejectedItems.length }}
              {{ uploadStore.rejectedItems.length === 1 ? 'file' : 'files' }}
            </p>
            <ul class="space-y-0.5 text-[11px]">
              <li v-for="item in uploadStore.rejectedItems" :key="`${item.name}-${item.reason}`" class="truncate">
                <strong class="font-semibold">{{ item.name }}</strong>: {{ item.reason }}
              </li>
            </ul>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-line-strong bg-elevated px-5 py-3.5">
          <p class="font-mono text-[11px] font-bold uppercase text-fg-muted tabular-nums">
            <template v-if="uploadableDrafts.length">
              {{ String(uploadableDrafts.length).padStart(2, '0') }}
              {{ uploadableDrafts.length === 1 ? 'FILE' : 'FILES' }} · {{ formatFileSize(totalBytes) }}
            </template>
            <template v-else>No files ready</template>
          </p>
          <div class="flex items-center gap-2">
            <button class="btn-ghost" type="button" @click="emit('close')">Cancel</button>
            <button
              class="btn-primary"
              type="button"
              :disabled="uploadableDrafts.length === 0"
              @click="emit('start')"
            >
              {{ uploadButtonLabel }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>
