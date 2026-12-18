<script setup lang="ts">
import { computed } from 'vue'
import { Laptop, Plus, Upload, WifiOff, X } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { uploadAccept } from '../utils/uploadFiles'
import VaultHeader from '../components/VaultHeader.vue'
import FolderCard from '../components/FolderCard.vue'
import VaultCard from '../components/VaultCard.vue'
import LibraryMoveDialog from '../components/library/LibraryMoveDialog.vue'
import LibraryTransfersPanel from '../components/library/LibraryTransfersPanel.vue'

import { getMangaCoverUrl } from '../api/manga'
import { useLibraryView } from '../composables/useLibraryView'

const {
  localLibrary,
  mangaStore,
  uploadStore,
  folderStore,
  searchQuery,
  sourceFilter,
  sourceCounts,
  activeSourceLabel,
  devices,
  offlineNotice,
  dismissOfflineNotice,
  folderStatusMap,
  scrollContainer,
  actionError,
  actionPending,
  showActionDialog,
  showUploadDialog,
  showFolderDialog,
  showRenameFolderDialog,
  showDeleteFolderDialog,
  showTransfersPanel,
  showMoveDialog,
  fileInputRef,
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
  deleteDialogStyle,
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
  toggleActionDialog,
  closeFloatingDialogs,
  openFolderDialog,
  closeFolderDialog,
  closeRenameFolderDialog,
  closeDeleteFolderDialog,
  openFilePicker,
  createFolderFromDialog,
  renameFolderFromDialog,
  deleteFromFolderDialog,
  openTransfersPanel,
  closeTransfersPanel,
  handleFileInputChange,
  rejectUploadQueue,
  processAll,
} = useLibraryView()

const hasFloatingDialog = computed(
  () =>
    showActionDialog.value ||
    showUploadDialog.value ||
    showFolderDialog.value ||
    showRenameFolderDialog.value ||
    showDeleteFolderDialog.value,
)

const activeTransferCount = computed(
  () =>
    uploadStore.visibleTransfers.filter(
      (transfer) => transfer.status === 'active' || transfer.status === 'queued',
    ).length,
)
</script>

<template>
  <div class="h-full flex flex-col">
    <main ref="scrollContainer" class="min-h-0 flex-1 overflow-y-auto">
      <section class="min-h-full p-4 pb-40 md:p-6 md:pb-40 flex-1 bg-surface">
        <nav
          v-if="folderStore.path.length"
          aria-label="Folder breadcrumb"
          class="mb-4 flex items-center gap-1.5 overflow-x-auto whitespace-nowrap pb-2"
        >
          <button
            class="btn-ghost px-2.5 py-1 text-[11px] font-bold uppercase tracking-widest"
            type="button"
            @click="openRoot"
          >
            Library
          </button>
          <template v-for="folder in folderStore.path" :key="folder.id">
            <span
              class="material-symbols-outlined text-[14px] text-primary-container"
              aria-hidden="true"
            >
              chevron_right
            </span>
            <button
              class="px-2.5 py-1 text-[11px] font-bold uppercase tracking-widest"
              :class="
                folder.id === currentFolder?.id
                  ? 'border border-primary-container/50 bg-surface-container-low text-primary-container transition-colors hover:bg-surface-container-high'
                  : 'btn-ghost'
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
          :folder-count="filteredFolders.length"
          :media-count="totalMedia"
          @create-folder="openFolderDialog"
        />

        <div
          v-if="!localLibrary && devices.length > 0"
          class="mb-4 flex flex-wrap items-center justify-between gap-2 border border-outline-variant/25 bg-surface-container-low p-2"
        >
          <div
            role="group"
            aria-label="Filter library by source"
            class="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto"
          >
            <button
              type="button"
              class="sharp-focus inline-flex shrink-0 items-center gap-2 border px-3 py-1.5 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
              :class="
                sourceFilter === 'all'
                  ? 'border-primary-container bg-primary-container text-on-primary-container'
                  : 'border-transparent bg-surface-container text-on-surface-variant hover:border-outline-variant/45 hover:text-on-surface'
              "
              @click="sourceFilter = 'all'"
            >
              <span>All</span>
              <span class="opacity-75 tabular-nums">{{ sourceCounts.all }}</span>
            </button>
            <button
              type="button"
              class="sharp-focus inline-flex shrink-0 items-center gap-2 border px-3 py-1.5 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
              :class="
                sourceFilter === 'server'
                  ? 'border-primary-container bg-primary-container text-on-primary-container'
                  : 'border-transparent bg-surface-container text-on-surface-variant hover:border-outline-variant/45 hover:text-on-surface'
              "
              @click="sourceFilter = 'server'"
            >
              <span>Server</span>
              <span class="opacity-75 tabular-nums">{{ sourceCounts.server }}</span>
            </button>
            <button
              v-for="device in devices"
              :key="device.id"
              type="button"
              class="sharp-focus inline-flex shrink-0 items-center gap-2 border px-3 py-1.5 font-mono text-[11px] font-bold uppercase tracking-wider transition-colors"
              :class="
                sourceFilter === device.id
                  ? 'border-primary-container bg-primary-container text-on-primary-container'
                  : 'border-transparent bg-surface-container text-on-surface-variant hover:border-outline-variant/45 hover:text-on-surface'
              "
              @click="sourceFilter = device.id"
            >
              <span
                class="h-2 w-2 shrink-0"
                :class="
                  device.online
                    ? sourceFilter === device.id
                      ? 'bg-on-primary-container'
                      : 'bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]'
                    : 'bg-outline-variant/60'
                "
                aria-hidden="true"
              />
              <span>{{ device.name }}</span>
              <span class="opacity-75 tabular-nums">
                {{ sourceCounts.byDevice.get(device.id) ?? device.chapterCount }}
              </span>
            </button>
          </div>
          <RouterLink
            to="/settings#pc-library"
            class="btn-ghost shrink-0 px-2.5 py-1.5 font-mono text-[10px] font-bold uppercase tracking-widest"
          >
            <Laptop class="h-3.5 w-3.5 text-primary" aria-hidden="true" />
            Devices
          </RouterLink>
        </div>

        <div class="mb-6 grid">
          <div
            class="flex items-center gap-2 border border-outline-variant/30 bg-surface-container-low px-3 transition-[border-color,box-shadow] duration-150 focus-within:border-primary-container/70 focus-within:shadow-[inset_0_-2px_0_var(--color-primary-container)]"
          >
            <span class="material-symbols-outlined text-lg text-primary" aria-hidden="true"
              >search</span
            >
            <input
              v-model="searchQuery"
              type="search"
              aria-label="Search this folder"
              placeholder="Search this folder…"
              class="min-w-0 flex-1 bg-transparent py-2.5 text-sm text-on-surface outline-none placeholder:text-on-surface-variant"
            />
            <button
              v-if="searchQuery"
              type="button"
              class="btn-ghost h-7 w-7 p-0 text-on-surface-variant"
              aria-label="Clear search"
              @click="clearFilters"
            >
              <X class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>

        <div
          v-if="offlineNotice"
          role="status"
          class="mb-4 flex flex-wrap items-center justify-between gap-3 border border-outline-variant/40 border-l-4 border-l-secondary bg-surface-container-low px-4 py-3 text-sm"
        >
          <div class="flex min-w-0 items-center gap-3">
            <WifiOff class="h-4 w-4 shrink-0 text-secondary" aria-hidden="true" />
            <p class="min-w-0 text-on-surface-variant">
              <strong class="text-on-surface">{{ offlineNotice.title }}</strong> is stored on
              <strong class="text-on-surface">{{ offlineNotice.deviceName }}</strong
              >, which is currently offline. Turn on that device and open Ohara to read it.
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <RouterLink
              to="/settings#pc-library"
              class="btn-secondary px-3 py-1.5 text-[10px] font-bold uppercase tracking-wider"
            >
              Check devices
            </RouterLink>
            <button
              type="button"
              class="btn-icon h-8 w-8"
              aria-label="Dismiss offline notice"
              @click="dismissOfflineNotice"
            >
              <X class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </div>

        <p
          v-if="
            actionError &&
            !showFolderDialog &&
            !showRenameFolderDialog &&
            !showDeleteFolderDialog &&
            !showMoveDialog
          "
          role="alert"
          class="mb-4 bg-error-container p-4 text-sm text-on-error-container"
        >
          {{ actionError }}
        </p>

        <div
          v-if="mangaStore.loading || folderStore.loading"
          role="status"
          class="bg-surface-container-low p-8 text-sm text-on-surface-variant"
        >
          Loading folder…
        </div>
        <div v-else-if="mangaStore.error" class="text-error">{{ mangaStore.error }}</div>
        <div v-else-if="folderStore.error" class="text-error">
          {{ folderStore.error }}
        </div>

        <div v-else class="space-y-6">
          <section v-if="filteredFolders.length" aria-labelledby="folders-heading">
            <div class="mb-3 flex items-center gap-2">
              <h2
                id="folders-heading"
                class="text-sm font-bold uppercase tracking-widest text-on-surface"
              >
                Folders <span class="ml-2 text-secondary">{{ filteredFolders.length }}</span>
              </h2>
            </div>
            <div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,10rem),1fr))] gap-2">
              <FolderCard
                v-for="folder in filteredFolders"
                :key="folder.id"
                :folder="folder"
                :cover-chapter="folderCoverChapters.get(folder.id)"
                :read-only="localLibrary || folder.id < 0"
                :offline="
                  Boolean(
                    folderStatusMap.get(folder.id)?.hasAny &&
                      !folderStatusMap.get(folder.id)?.hasOnline,
                  )
                "
                :source-label="folder.id < 0 ? folderStatusMap.get(folder.id)?.deviceName : undefined"
                @open="openFolder"
                @rename="renameFolder"
                @move="moveFolder"
                @delete="deleteFolder"
              />
            </div>
          </section>
          <section v-if="hasVisibleMedia" aria-labelledby="files-heading" class="space-y-3">
            <h2
              id="files-heading"
              class="text-sm font-bold uppercase tracking-widest text-on-surface"
            >
              Manga
              <span class="ml-2 text-secondary">{{ filteredManga.length }}</span>
            </h2>
            <div
              v-if="hasVisibleMedia"
              class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5 xl:grid-cols-6 2xl:grid-cols-8"
            >
              <VaultCard
                v-for="manga in filteredManga"
                :key="`manga-${manga.id}`"
                :manga="manga"
                :coverUrl="getMangaCoverUrl(manga.id)"
                :read-only="localLibrary || manga.id < 0"
                :category="manga.id < 0 ? 'DEVICE_SYNC' : 'MANGA_ARCHIVE'"
                :stats="`${manga.currentPage} / ${manga.pageCount} PAGES`"
                @click="openManga"
                @move="moveMedia"
                @delete="deleteManga"
              />
            </div>
          </section>
          <div
            v-if="!filteredFolders.length && !hasVisibleMedia"
            class="bg-surface-container-low p-8 md:p-12"
          >
            <span class="material-symbols-outlined mb-5 text-5xl text-primary" aria-hidden="true"
              >folder_open</span
            >
            <template v-if="searchQuery || sourceFilter !== 'all'">
              <h2 class="text-2xl font-bold uppercase tracking-tight">No matching items</h2>
              <p class="mt-3 text-sm text-on-surface-variant">
                <template v-if="sourceFilter !== 'all' && !searchQuery">
                  No chapters from <strong class="text-on-surface">{{ activeSourceLabel }}</strong>
                  in this folder.
                </template>
                <template v-else>
                  Try another search or show all sources in this folder.
                </template>
              </p>
              <button
                type="button"
                class="btn-primary mt-6 px-4 py-3 text-xs font-bold uppercase tracking-wider"
                @click="clearFilters"
              >
                Show all sources
              </button>
            </template>
            <template v-else-if="localLibrary">
              <h2 class="text-2xl font-bold uppercase tracking-tight">No local manga here</h2>
              <p class="mt-3 text-sm text-on-surface-variant">
                Add CBZ files to a shared folder on the PC, then refresh after the next scan.
              </p>
            </template>
            <template v-else>
              <h2 class="text-2xl font-bold uppercase tracking-tight">Room for your collection</h2>
              <p class="mt-3 text-sm text-on-surface-variant">
                Upload CBZ archives to this server or connect your PC or laptop to stream your local
                folders.
              </p>
              <div class="mt-6 flex flex-wrap gap-2.5">
                <button
                  type="button"
                  class="btn-primary px-4 py-3 text-xs font-bold uppercase tracking-wider"
                  @click="openFilePicker"
                >
                  <Upload class="h-4 w-4" aria-hidden="true" />
                  Upload files
                </button>
                <RouterLink
                  to="/settings#pc-library"
                  class="btn-secondary px-4 py-3 text-xs font-bold uppercase tracking-wider"
                >
                  <Laptop class="h-4 w-4 text-primary" aria-hidden="true" />
                  Connect a device
                </RouterLink>
              </div>
            </template>
          </div>
        </div>
      </section>

      <input
        ref="fileInputRef"
        class="hidden"
        type="file"
        multiple
        :accept="uploadAccept"
        @change="handleFileInputChange"
      />

      <button
        v-if="hasFloatingDialog"
        class="fixed inset-0 z-30 cursor-default bg-transparent"
        type="button"
        aria-label="Close floating actions"
        @click="closeFloatingDialogs"
      ></button>

      <div
        v-if="!localLibrary"
        class="fixed right-6 z-40 flex flex-col gap-2.5 bottom-[calc(1.5rem+env(safe-area-inset-bottom))]"
      >
        <button
          class="btn-secondary relative h-12 w-12 p-0 shadow-[0_10px_24px_rgba(0,0,0,0.35)]"
          type="button"
          aria-label="Open active transfers panel"
          title="Active transfers"
          @click="openTransfersPanel"
        >
          <Upload class="h-4 w-4" aria-hidden="true" />
          <span
            v-if="activeTransferCount > 0"
            class="absolute -right-1 -top-1 flex min-h-4.5 min-w-4.5 items-center justify-center bg-secondary-container px-1 font-mono text-[9px] font-black leading-none text-on-secondary-container"
          >
            {{ activeTransferCount }}
          </span>
        </button>

        <div class="relative">
          <Transition name="fab-pop">
            <div
              v-if="showUploadDialog"
              class="absolute bottom-15 right-0 w-72 border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-3 shadow-[0_16px_40px_rgba(0,0,0,0.5)] backdrop-blur-md"
            >
              <div v-if="uploadStore.draftItems.length" class="bg-surface-container-low p-2.5">
                <div class="mb-2 flex items-center justify-between">
                  <span class="text-[9px] font-black uppercase tracking-widest text-secondary">
                    In_Queue
                  </span>
                  <span class="font-mono text-[10px] font-bold text-primary-container">
                    {{ String(uploadStore.draftItems.length).padStart(2, '0') }}
                  </span>
                </div>

                <ul class="max-h-40 space-y-1.5 overflow-y-auto">
                  <li
                    v-for="item in uploadStore.draftItems"
                    :key="item.id"
                    class="flex items-center justify-between gap-2 text-xs text-on-surface"
                    :title="item.name"
                  >
                    <span class="truncate">{{ item.name }}</span>
                    <span
                      v-if="item.status === 'exists'"
                      class="shrink-0 text-[10px] text-on-surface-variant"
                      >Already exists</span
                    >
                  </li>
                </ul>
              </div>

              <p
                v-if="uploadStore.rejectedItems.length > 0"
                class="mt-2 text-[9px] font-bold uppercase tracking-widest text-error"
              >
                Rejected: {{ uploadStore.rejectedItems.join(', ') }}
              </p>

              <div v-if="uploadStore.draftItems.length" class="mt-3 grid grid-cols-2 gap-2">
                <button
                  class="btn-secondary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="button"
                  @click="rejectUploadQueue"
                >
                  Reject
                </button>
                <button
                  class="btn-primary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="button"
                  @click="processAll"
                >
                  Confirm
                </button>
              </div>
            </div>
          </Transition>

          <Transition name="fab-pop">
            <form
              v-if="showFolderDialog"
              class="absolute bottom-15 right-0 w-72 border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-3 shadow-[0_16px_40px_rgba(0,0,0,0.5)] backdrop-blur-md"
              @submit.prevent="createFolderFromDialog"
              :aria-busy="actionPending"
            >
              <p
                v-if="actionError"
                role="alert"
                class="mb-3 bg-error-container p-3 text-xs text-on-error-container"
              >
                {{ actionError }}
              </p>
              <label
                for="new-folder-name"
                class="block text-[10px] font-black uppercase tracking-widest text-secondary"
              >
                New folder
              </label>
              <input
                id="new-folder-name"
                ref="newFolderInputRef"
                v-model="newFolderName"
                class="mt-2 w-full border border-outline-variant/35 bg-surface-container-high px-3 py-2.5 text-sm font-bold uppercase tracking-tight text-on-surface outline-none transition-colors focus:border-primary-container"
                type="text"
                autocomplete="off"
                placeholder="FOLDER_NAME"
              />
              <div class="mt-3 grid grid-cols-2 gap-2">
                <button
                  class="btn-secondary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="button"
                  @click="closeFolderDialog"
                >
                  Cancel
                </button>
                <button
                  class="btn-primary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="submit"
                  :disabled="actionPending || !newFolderName.trim()"
                >
                  Confirm
                </button>
              </div>
            </form>
          </Transition>

          <Transition name="fab-pop">
            <form
              v-if="showRenameFolderDialog"
              class="absolute bottom-15 right-0 w-72 border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-3 shadow-[0_16px_40px_rgba(0,0,0,0.5)] backdrop-blur-md"
              @submit.prevent="renameFolderFromDialog"
              :aria-busy="actionPending"
            >
              <p
                v-if="actionError"
                role="alert"
                class="mb-3 bg-error-container p-3 text-xs text-on-error-container"
              >
                {{ actionError }}
              </p>
              <label
                for="rename-folder-name"
                class="block text-[10px] font-black uppercase tracking-widest text-secondary"
              >
                Rename folder
              </label>
              <p
                class="mt-1 truncate text-[10px] font-bold uppercase tracking-widest text-on-surface-variant"
              >
                {{ renamingFolder?.name }}
              </p>
              <input
                id="rename-folder-name"
                ref="renameFolderInputRef"
                v-model="renameFolderName"
                class="mt-2 w-full border border-outline-variant/35 bg-surface-container-high px-3 py-2.5 text-sm font-bold uppercase tracking-tight text-on-surface outline-none transition-colors focus:border-primary-container"
                type="text"
                autocomplete="off"
                placeholder="FOLDER_NAME"
              />
              <div class="mt-3 grid grid-cols-2 gap-2">
                <button
                  class="btn-secondary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="button"
                  @click="closeRenameFolderDialog"
                >
                  Cancel
                </button>
                <button
                  class="btn-primary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="submit"
                  :disabled="actionPending || !renameFolderName.trim()"
                >
                  Confirm
                </button>
              </div>
            </form>
          </Transition>

          <Transition name="menu-pop">
            <form
              v-if="showDeleteFolderDialog"
              class="fixed z-40 w-72 border border-outline-variant/55 border-t-2 border-t-error bg-surface-container-lowest/95 p-3 shadow-[0_16px_40px_rgba(0,0,0,0.5)] backdrop-blur-md"
              :style="deleteDialogStyle"
              @submit.prevent="deleteFromFolderDialog"
              :aria-busy="actionPending"
            >
              <p
                v-if="actionError"
                role="alert"
                class="mb-3 bg-error-container p-3 text-xs text-on-error-container"
              >
                {{ actionError }}
              </p>
              <label class="block text-[10px] font-black uppercase tracking-widest text-error">
                Delete_{{ deletingSubjectType }}
              </label>
              <div class="mt-2 border border-outline-variant/25 bg-surface-container-low p-3">
                <p class="truncate text-sm font-black uppercase tracking-tight text-on-surface">
                  {{ deletingSubjectName }}
                </p>
                <p
                  class="mt-2 text-[10px] font-bold uppercase leading-relaxed tracking-wider text-on-surface-variant"
                >
                  {{ deletingImpactText }}
                </p>
              </div>
              <div class="mt-3 grid grid-cols-2 gap-2">
                <button
                  class="btn-secondary px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="button"
                  @click="closeDeleteFolderDialog"
                >
                  Cancel
                </button>
                <button
                  class="btn-danger px-3 py-2 text-[10px] font-black uppercase tracking-widest"
                  type="submit"
                  :disabled="actionPending || (!deletingFolder && !deletingMedia)"
                >
                  Delete
                </button>
              </div>
            </form>
          </Transition>

          <Transition name="fab-pop">
            <div
              v-if="showActionDialog"
              class="absolute bottom-15 right-0 w-52 border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-1.5 shadow-[0_16px_40px_rgba(0,0,0,0.5)] backdrop-blur-md"
            >
              <button
                class="btn-primary w-full justify-start gap-3 px-3 py-3 text-left text-[11px] font-black uppercase tracking-[0.14em]"
                type="button"
                @click="openFilePicker"
              >
                <span class="material-symbols-outlined text-lg" aria-hidden="true"
                  >upload_file</span
                >
                Upload_File
              </button>
              <button
                class="btn-secondary mt-1.5 w-full justify-start gap-3 px-3 py-3 text-left text-[11px] font-black uppercase tracking-[0.14em]"
                type="button"
                @click="openFolderDialog"
              >
                <span
                  class="material-symbols-outlined text-lg text-primary-container"
                  aria-hidden="true"
                  >create_new_folder</span
                >
                New_Folder
              </button>
            </div>
          </Transition>

          <button
            class="btn-primary h-12 w-12 p-0 shadow-[0_10px_24px_rgba(0,0,0,0.4)]"
            type="button"
            :aria-label="hasFloatingDialog ? 'Close folder actions' : 'Open folder actions'"
            :aria-expanded="hasFloatingDialog"
            @click="toggleActionDialog"
          >
            <Plus
              class="h-6 w-6 transition-transform duration-150 ease-out"
              :class="hasFloatingDialog ? 'rotate-45' : ''"
              :stroke-width="2.5"
              aria-hidden="true"
            />
          </button>
        </div>
      </div>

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

      <LibraryTransfersPanel
        v-if="showTransfersPanel"
        :uploadStore="uploadStore"
        @close="closeTransfersPanel"
      />
    </main>
  </div>
</template>
