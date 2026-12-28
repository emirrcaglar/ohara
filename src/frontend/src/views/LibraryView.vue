<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronRight, FolderOpen, Laptop, Search, Upload, WifiOff, X } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { droppedUploadFiles } from '../utils/uploadFiles'
import VaultHeader from '../components/VaultHeader.vue'
import FolderCard from '../components/FolderCard.vue'
import VaultCard from '../components/VaultCard.vue'
import LibraryMoveDialog from '../components/library/LibraryMoveDialog.vue'
import LibraryUploadModal from '../components/library/LibraryUploadModal.vue'

import { getMangaCoverUrl } from '../api/manga'
import { useLibraryView } from '../composables/useLibraryView'
import type { Folder, MangaRow } from '../types/api'

const {
  localLibrary,
  mangaStore,
  uploadStore,
  folderStore,
  searchQuery,
  sourceFilter,
  sourceCounts,
  formatFilter,
  formatCounts,
  activeSourceLabel,
  devices,
  offlineNotice,
  dismissOfflineNotice,
  folderStatusMap,
  scrollContainer,
  actionError,
  actionPending,
  showUploadDialog,
  showFolderDialog,
  showRenameFolderDialog,
  showDeleteFolderDialog,
  showMoveDialog,
  newFolderInputRef,
  renameFolderInputRef,
  newFolderName,
  renameFolderName,
  renamingFolder,
  deletingFolder,
  deletingMedia,
  expandedBreadcrumbs,
  filteredManga,
  totalMedia,
  currentFolder,
  folderCoverChapters,
  filteredFolders,
  clearFilters,
  renameFolder,
  moveFolder,
  deleteFolder,
  hasVisibleMedia,
  moveDestinationOptions,
  movingSubjectName,
  deletingSubjectName,
  deletingSubjectType,
  deletingImpactText,
  openFolder,
  openRoot,
  folderName,
  breadcrumbKey,
  breadcrumbParts,
  visibleBreadcrumbParts,
  isBreadcrumbCollapsed,
  toggleBreadcrumb,
  closeMoveDialog,
  selectMoveDestination,
  openManga,
  moveMedia,
  deleteManga,
  openFolderDialog,
  closeFolderDialog,
  closeRenameFolderDialog,
  closeDeleteFolderDialog,
  openFilePicker,
  createFolderFromDialog,
  renameFolderFromDialog,
  deleteFromFolderDialog,
  openTransfersPanel,
  handleFilesDropped,
  rejectUploadQueue,
  processAll,
} = useLibraryView()

const deviceUploadError = ref<string | null>(null)
const isDraggingFiles = ref(false)
let dragDepth = 0

function eventHasFiles(event: DragEvent): boolean {
  return Boolean(!localLibrary.value && event.dataTransfer?.types?.includes('Files'))
}

function handlePageDragEnter(event: DragEvent) {
  if (!eventHasFiles(event)) return
  dragDepth++
  isDraggingFiles.value = true
}

function handlePageDragOver(event: DragEvent) {
  if (!eventHasFiles(event)) return
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
}

function handlePageDragLeave(event: DragEvent) {
  if (!eventHasFiles(event)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) isDraggingFiles.value = false
}

async function handlePageDrop(event: DragEvent) {
  dragDepth = 0
  isDraggingFiles.value = false
  if (!eventHasFiles(event)) return
  const files = await droppedUploadFiles(event.dataTransfer)
  await handleFilesDropped(files)
}

const activeUploadDefaultFolderId = computed(() =>
  currentFolder.value && currentFolder.value.id > 0 ? currentFolder.value.id : null,
)

const dropDestinationLabel = computed(() =>
  currentFolder.value && currentFolder.value.id > 0 ? currentFolder.value.name : 'Library (root)',
)

const activeTransferCount = computed(
  () =>
    uploadStore.visibleTransfers.filter(
      (transfer) => transfer.status === 'active' || transfer.status === 'queued',
    ).length,
)

const folderDeviceItems = computed(() => {
  const parentById = new Map(folderStore.allFolders.map((f) => [f.id, f.parentId]))
  const map = new Map<number, MangaRow[]>()
  if (localLibrary.value) return map
  for (const item of mangaStore.items) {
    if (item.id >= 0 || item.online === false) continue
    let fid = item.folderId
    while (fid !== null) {
      const list = map.get(fid) ?? []
      list.push(item)
      map.set(fid, list)
      fid = parentById.get(fid) ?? null
    }
  }
  return map
})

const uploadableCurrentChapters = computed(() =>
  localLibrary.value ? [] : filteredManga.value.filter((item) => item.id < 0 && item.online !== false),
)

async function uploadDeviceBatch(items: MangaRow[], folderId: number | null) {
  if (!items.length) return
  deviceUploadError.value = null
  const err = await uploadStore.uploadBatchFromDevice(items, folderId)
  if (err) deviceUploadError.value = err
}

function handleUploadFolder(folder: Folder) {
  void uploadDeviceBatch(folderDeviceItems.value.get(folder.id) ?? [], folder.id > 0 ? folder.id : null)
}

function handleUploadCurrentFolder() {
  const destId = currentFolder.value && currentFolder.value.id > 0 ? currentFolder.value.id : null
  void uploadDeviceBatch(uploadableCurrentChapters.value, destId)
}
</script>

<template>
  <div
    class="relative flex h-full flex-col"
    @dragenter.prevent="handlePageDragEnter"
    @dragover.prevent="handlePageDragOver"
    @dragleave.prevent="handlePageDragLeave"
    @drop.prevent="handlePageDrop"
  >
    <div
      v-if="isDraggingFiles"
      class="pointer-events-none fixed inset-0 z-40 flex items-center justify-center bg-canvas/85 p-6 backdrop-blur-[2px]"
      aria-hidden="true"
    >
      <div class="press-frame flex max-w-md flex-col items-center gap-3 border-dashed border-accent px-8 py-10 text-center">
        <Upload class="h-8 w-8 text-accent" :stroke-width="2" />
        <p class="font-display text-lg font-bold uppercase text-fg">Drop files to upload</p>
        <p class="font-mono text-xs text-fg-muted">
          CBZ, EPUB, or PDF → <strong class="text-fg">{{ dropDestinationLabel }}</strong>
        </p>
      </div>
    </div>

    <main ref="scrollContainer" class="min-h-0 flex-1 overflow-y-auto px-4 py-6 md:px-8 md:py-8">
      <div class="mx-auto max-w-6xl pb-8">
        <nav
          v-if="folderStore.path.length"
          aria-label="Folder breadcrumb"
          class="mb-3 flex items-center gap-1 overflow-x-auto whitespace-nowrap font-mono text-[11px] font-bold uppercase tracking-wider text-fg-muted"
        >
          <button
            class="focus-ring rounded-[2px] px-1.5 py-1 transition-colors hover:bg-elevated hover:text-fg"
            type="button"
            @click="openRoot"
          >
            Library
          </button>
          <template v-for="folder in folderStore.path" :key="folder.id">
            <ChevronRight class="h-3.5 w-3.5 shrink-0 text-accent" aria-hidden="true" />
            <button
              class="focus-ring rounded-[2px] px-1.5 py-1 transition-colors"
              :class="
                folder.id === currentFolder?.id
                  ? 'bg-elevated text-accent'
                  : 'hover:bg-elevated hover:text-fg'
              "
              type="button"
              :aria-current="folder.id === currentFolder?.id ? 'page' : undefined"
              @click="openFolder(folder)"
            >
              {{ folder.name }}
            </button>
          </template>
        </nav>

        <VaultHeader
          :title="currentFolder?.name ?? (localLibrary ? 'LAN library' : 'Library')"
          :read-only="localLibrary || (currentFolder?.id ?? 0) < 0"
          :local-library="localLibrary"
          :folder-count="filteredFolders.length"
          :media-count="totalMedia"
          :active-transfer-count="activeTransferCount"
          :uploadable-device-count="uploadableCurrentChapters.length"
          @create-folder="openFolderDialog"
          @upload="openFilePicker"
          @upload-device-chapters="handleUploadCurrentFolder"
          @open-transfers="openTransfersPanel"
        />

        <!-- Search, Format Tabs & Source Filters -->
        <div class="mb-6 flex flex-col gap-3">
          <div class="flex flex-col gap-2.5 sm:flex-row sm:items-center">
            <div class="relative flex min-w-0 flex-1 items-center">
              <Search
                class="pointer-events-none absolute left-3 h-4 w-4 text-fg-subtle"
                :stroke-width="2"
                aria-hidden="true"
              />
              <input
                v-model="searchQuery"
                type="search"
                aria-label="Search this folder"
                placeholder="Search this folder…"
                class="input-field pl-9 pr-9 font-mono text-xs"
              />
              <button
                v-if="searchQuery"
                type="button"
                class="btn-icon absolute right-1.5 h-7 w-7"
                aria-label="Clear search"
                @click="searchQuery = ''"
              >
                <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
              </button>
            </div>

            <div
              role="tablist"
              aria-label="Filter library by format"
              class="inline-flex shrink-0 items-center self-start overflow-x-auto rounded-[2px] border border-line-strong bg-surface p-0.5 sm:self-auto"
            >
              <button
                v-for="tab in (['all', 'cbz', 'epub', 'pdf'] as const)"
                :key="tab"
                type="button"
                role="tab"
                :aria-selected="formatFilter === tab"
                class="focus-ring inline-flex shrink-0 items-center gap-1.5 rounded-[1px] px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-[0.12em] transition-colors"
                :class="
                  formatFilter === tab
                    ? 'bg-accent text-accent-fg'
                    : 'text-fg-muted hover:bg-elevated hover:text-fg'
                "
                @click="formatFilter = tab"
              >
                <span>{{ tab === 'all' ? 'All' : tab.toUpperCase() }}</span>
                <span class="opacity-75 tabular-nums">{{ formatCounts[tab] }}</span>
              </button>
            </div>
          </div>

          <div
            v-if="!localLibrary && devices.length > 0"
            class="flex flex-wrap items-center justify-between gap-2"
          >
            <div
              role="group"
              aria-label="Filter library by source"
              class="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto pb-0.5"
            >
              <button
                type="button"
                class="focus-ring inline-flex shrink-0 items-center gap-1.5 rounded-[2px] border px-2.5 py-1 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
                :class="
                  sourceFilter === 'all'
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-surface text-fg-muted hover:border-line-strong hover:text-fg'
                "
                @click="sourceFilter = 'all'"
              >
                <span>All</span>
                <span class="opacity-80 tabular-nums">{{ sourceCounts.all }}</span>
              </button>

              <button
                type="button"
                class="focus-ring inline-flex shrink-0 items-center gap-1.5 rounded-[2px] border px-2.5 py-1 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
                :class="
                  sourceFilter === 'server'
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-surface text-fg-muted hover:border-line-strong hover:text-fg'
                "
                @click="sourceFilter = 'server'"
              >
                <span>Server</span>
                <span class="opacity-80 tabular-nums">{{ sourceCounts.server }}</span>
              </button>

              <button
                v-for="device in devices"
                :key="device.id"
                type="button"
                class="focus-ring inline-flex shrink-0 items-center gap-1.5 rounded-[2px] border px-2.5 py-1 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
                :class="
                  sourceFilter === device.id
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-surface text-fg-muted hover:border-line-strong hover:text-fg'
                "
                @click="sourceFilter = device.id"
              >
                <span
                  class="h-1.5 w-1.5 shrink-0 rounded-full"
                  :class="
                    device.online
                      ? sourceFilter === device.id
                        ? 'bg-accent-fg'
                        : 'led-online'
                      : 'bg-fg-subtle'
                  "
                  aria-hidden="true"
                />
                <span>{{ device.name }}</span>
                <span class="opacity-80 tabular-nums">
                  {{ sourceCounts.byDevice.get(device.id) ?? device.chapterCount }}
                </span>
              </button>
            </div>

            <RouterLink to="/settings#pc-library" class="btn-ghost shrink-0 text-[11px]">
              <Laptop class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
              <span>Devices</span>
            </RouterLink>
          </div>
        </div>

        <!-- Offline notice -->
        <div
          v-if="offlineNotice"
          role="status"
          class="press-card mb-5 flex flex-wrap items-center justify-between gap-3 border-l-4 border-l-accent px-4 py-3 text-xs"
        >
          <div class="flex min-w-0 items-center gap-2.5">
            <WifiOff class="h-4 w-4 shrink-0 text-accent" :stroke-width="2" aria-hidden="true" />
            <p class="min-w-0 text-fg-muted">
              <strong class="font-semibold text-fg">{{ offlineNotice.title }}</strong> is stored on
              <strong class="font-semibold text-fg">{{ offlineNotice.deviceName }}</strong>, which is
              currently offline.
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <RouterLink to="/settings#pc-library" class="btn-secondary px-2.5 py-1 text-[11px]">
              Check devices
            </RouterLink>
            <button
              type="button"
              class="btn-icon h-7 w-7"
              aria-label="Dismiss offline notice"
              @click="dismissOfflineNotice"
            >
              <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            </button>
          </div>
        </div>

        <!-- Action error -->
        <p
          v-if="
            (actionError || deviceUploadError) &&
            !showFolderDialog &&
            !showRenameFolderDialog &&
            !showDeleteFolderDialog &&
            !showMoveDialog
          "
          role="alert"
          class="mb-5 rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
        >
          {{ actionError || deviceUploadError }}
        </p>

        <!-- Loading / Error / Content -->
        <div
          v-if="mangaStore.loading || folderStore.loading"
          role="status"
          class="press-card p-8 font-mono text-xs uppercase tracking-wider text-fg-muted"
        >
          Loading folder…
        </div>
        <div
          v-else-if="mangaStore.error"
          class="rounded-[2px] border border-danger bg-danger-soft px-4 py-3 font-mono text-xs text-danger"
        >
          {{ mangaStore.error }}
        </div>
        <div
          v-else-if="folderStore.error"
          class="rounded-[2px] border border-danger bg-danger-soft px-4 py-3 font-mono text-xs text-danger"
        >
          {{ folderStore.error }}
        </div>

        <div v-else class="space-y-8">
          <section v-if="filteredFolders.length" aria-labelledby="folders-heading">
            <div class="mb-3.5 flex items-baseline justify-between gap-2 border-b border-line pb-2">
              <h2 id="folders-heading" class="section-stamp text-fg">Folders</h2>
              <span class="font-mono text-[11px] font-semibold text-fg-subtle tabular-nums">
                {{ String(filteredFolders.length).padStart(2, '0') }}
              </span>
            </div>

            <div class="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
              <FolderCard
                v-for="(folder, idx) in filteredFolders"
                :key="folder.id"
                :folder="folder"
                :index="idx"
                :cover-chapter="folderCoverChapters.get(folder.id)"
                :read-only="localLibrary || folder.id < 0"
                :offline="
                  Boolean(
                    folderStatusMap.get(folder.id)?.hasAny &&
                      !folderStatusMap.get(folder.id)?.hasOnline,
                  )
                "
                :source-label="folder.id < 0 ? folderStatusMap.get(folder.id)?.deviceName : undefined"
                :uploadable-count="folderDeviceItems.get(folder.id)?.length ?? 0"
                @open="openFolder"
                @rename="renameFolder"
                @move="moveFolder"
                @delete="deleteFolder"
                @upload-folder="handleUploadFolder"
              />
            </div>
          </section>

          <section v-if="hasVisibleMedia" aria-labelledby="files-heading">
            <div class="mb-3.5 flex items-baseline justify-between gap-2 border-b border-line pb-2">
              <h2 id="files-heading" class="section-stamp text-fg">Chapters</h2>
              <span class="font-mono text-[11px] font-semibold text-fg-subtle tabular-nums">
                {{ String(filteredManga.length).padStart(2, '0') }}
              </span>
            </div>

            <div class="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
              <VaultCard
                v-for="(manga, idx) in filteredManga"
                :key="`manga-${manga.id}`"
                :manga="manga"
                :index="idx"
                :coverUrl="getMangaCoverUrl(manga.id)"
                :read-only="localLibrary || manga.id < 0"
                :can-upload-to-server="!localLibrary && manga.id < 0"
                @click="openManga"
                @move="moveMedia"
                @delete="deleteManga"
                @open-transfers="openTransfersPanel"
                @upload-error="deviceUploadError = $event"
              />
            </div>
          </section>

          <!-- Empty State -->
          <div v-if="!filteredFolders.length && !hasVisibleMedia" class="press-frame px-6 py-14 text-center md:py-16">
            <div
              class="mx-auto mb-4 flex h-11 w-11 items-center justify-center rounded-[2px] border border-line-strong bg-elevated text-accent"
            >
              <FolderOpen class="h-5 w-5" :stroke-width="2" aria-hidden="true" />
            </div>

            <template v-if="searchQuery || sourceFilter !== 'all' || formatFilter !== 'all'">
              <h2 class="font-display text-lg font-bold uppercase text-fg">No matching items</h2>
              <p class="mx-auto mt-1.5 max-w-sm text-sm text-fg-muted">
                <template v-if="formatFilter !== 'all' && !searchQuery && sourceFilter === 'all'">
                  No <strong class="text-fg">{{ formatFilter.toUpperCase() }}</strong> files in this
                  folder.
                </template>
                <template v-else-if="sourceFilter !== 'all' && !searchQuery">
                  No items from <strong class="text-fg">{{ activeSourceLabel }}</strong> match the
                  active filters.
                </template>
                <template v-else>
                  Try another search or reset your active filters.
                </template>
              </p>
              <button type="button" class="btn-secondary mt-5" @click="clearFilters">
                Reset filters
              </button>
            </template>

            <template v-else-if="localLibrary">
              <h2 class="font-display text-lg font-bold uppercase text-fg">No local files here</h2>
              <p class="mx-auto mt-1.5 max-w-sm text-sm text-fg-muted">
                Add CBZ, EPUB, or PDF files to a shared folder on the PC, then refresh after the next scan.
              </p>
            </template>

            <template v-else>
              <h2 class="font-display text-lg font-bold uppercase text-fg">Library empty</h2>
              <p class="mx-auto mt-1.5 max-w-sm text-sm text-fg-muted">
                Upload CBZ, EPUB, or PDF files to this server or connect your PC to stream local folders.
              </p>
              <div class="mt-6 flex flex-wrap justify-center gap-2.5">
                <button
                  v-if="(currentFolder?.id ?? 0) >= 0"
                  type="button"
                  class="btn-primary"
                  @click="openFilePicker"
                >
                  <Upload class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
                  <span>Upload files</span>
                </button>
                <RouterLink to="/settings#pc-library" class="btn-secondary">
                  <Laptop class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                  <span>Connect a device</span>
                </RouterLink>
              </div>
            </template>
          </div>
        </div>
      </div>

      <LibraryUploadModal
        v-if="showUploadDialog"
        :uploadStore="uploadStore"
        :folders="folderStore.allFolders"
        :default-folder-id="activeUploadDefaultFolderId"
        :folder-name="folderName"
        @close="rejectUploadQueue"
        @start="processAll"
      />

      <!-- New Folder Modal -->
      <Teleport to="body">
        <div
          v-if="showFolderDialog"
          class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-label="New folder"
          @click.self="closeFolderDialog"
        >
          <form
            class="press-frame w-full max-w-sm p-5"
            :aria-busy="actionPending"
            @submit.prevent="createFolderFromDialog"
          >
            <p class="section-stamp">Create</p>
            <h3 class="font-display text-base font-bold uppercase text-fg">New folder</h3>

            <p
              v-if="actionError"
              role="alert"
              class="mt-3 rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
            >
              {{ actionError }}
            </p>

            <div class="mt-4 space-y-1.5">
              <label for="new-folder-name" class="section-stamp block">Folder name</label>
              <input
                id="new-folder-name"
                ref="newFolderInputRef"
                v-model="newFolderName"
                class="input-field font-mono"
                type="text"
                autocomplete="off"
                placeholder="e.g. Vagabond"
              />
            </div>

            <div class="mt-5 flex justify-end gap-2">
              <button class="btn-ghost" type="button" @click="closeFolderDialog">Cancel</button>
              <button
                class="btn-primary"
                type="submit"
                :disabled="actionPending || !newFolderName.trim()"
              >
                Create
              </button>
            </div>
          </form>
        </div>
      </Teleport>

      <!-- Rename Folder Modal -->
      <Teleport to="body">
        <div
          v-if="showRenameFolderDialog"
          class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-label="Rename folder"
          @click.self="closeRenameFolderDialog"
        >
          <form
            class="press-frame w-full max-w-sm p-5"
            :aria-busy="actionPending"
            @submit.prevent="renameFolderFromDialog"
          >
            <p class="section-stamp">Edit</p>
            <h3 class="font-display text-base font-bold uppercase text-fg">Rename folder</h3>
            <p class="mt-0.5 truncate font-mono text-xs text-fg-muted">{{ renamingFolder?.name }}</p>

            <p
              v-if="actionError"
              role="alert"
              class="mt-3 rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
            >
              {{ actionError }}
            </p>

            <div class="mt-4 space-y-1.5">
              <label for="rename-folder-name" class="section-stamp block">New name</label>
              <input
                id="rename-folder-name"
                ref="renameFolderInputRef"
                v-model="renameFolderName"
                class="input-field font-mono"
                type="text"
                autocomplete="off"
                placeholder="Folder name"
              />
            </div>

            <div class="mt-5 flex justify-end gap-2">
              <button class="btn-ghost" type="button" @click="closeRenameFolderDialog">Cancel</button>
              <button
                class="btn-primary"
                type="submit"
                :disabled="actionPending || !renameFolderName.trim()"
              >
                Save
              </button>
            </div>
          </form>
        </div>
      </Teleport>

      <!-- Delete Confirmation Modal -->
      <Teleport to="body">
        <div
          v-if="showDeleteFolderDialog"
          class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-label="Confirm deletion"
          @click.self="closeDeleteFolderDialog"
        >
          <form
            class="press-frame w-full max-w-sm p-5"
            :aria-busy="actionPending"
            @submit.prevent="deleteFromFolderDialog"
          >
            <p class="section-stamp text-danger">Confirm</p>
            <h3 class="font-display text-base font-bold uppercase text-fg">
              Delete {{ deletingSubjectType.toLowerCase().replace(/_/g, ' ') }}?
            </h3>

            <p
              v-if="actionError"
              role="alert"
              class="mt-3 rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
            >
              {{ actionError }}
            </p>

            <div class="mt-3 rounded-[2px] border border-line bg-elevated p-3">
              <p class="truncate font-display text-sm font-bold uppercase text-fg">
                {{ deletingSubjectName }}
              </p>
              <p class="mt-1 text-xs leading-relaxed text-fg-muted">{{ deletingImpactText }}</p>
            </div>

            <div class="mt-5 flex justify-end gap-2">
              <button class="btn-ghost" type="button" @click="closeDeleteFolderDialog">Cancel</button>
              <button
                class="btn-danger"
                type="submit"
                :disabled="actionPending || (!deletingFolder && !deletingMedia)"
              >
                Delete
              </button>
            </div>
          </form>
        </div>
      </Teleport>

      <LibraryMoveDialog
        v-if="showMoveDialog"
        :movingSubjectName="movingSubjectName"
        :error="actionError"
        :pending="actionPending"
        :moveDestinationOptions="moveDestinationOptions"
        :expandedBreadcrumbs="expandedBreadcrumbs"
        :folderName="folderName"
        :breadcrumbKey="breadcrumbKey"
        :breadcrumbParts="breadcrumbParts"
        :visibleBreadcrumbParts="visibleBreadcrumbParts"
        :isBreadcrumbCollapsed="isBreadcrumbCollapsed"
        @close="closeMoveDialog"
        @selectDestination="selectMoveDestination"
        @toggleBreadcrumb="toggleBreadcrumb"
      />
    </main>
  </div>
</template>
