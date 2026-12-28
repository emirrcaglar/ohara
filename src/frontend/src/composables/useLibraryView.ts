import { ref, computed, nextTick, onMounted, onBeforeUnmount, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMangaStore } from '../stores/manga'
import { useUploadStore } from '../stores/upload'
import { useFolderStore } from '../stores/folder'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { probeLocalBridge } from '../api/localBridge'
import type { MangaRow, Folder, MediaFormat } from '../types/api'
import { getMediaFormat } from '../types/api'
import { folderSlug } from './useLibrarySlugs'
import { matchesMangaSearch } from '../utils/mangaMetadata'
import { selectFolderCoverChapters } from '../utils/folderCovers'

export type LibrarySourceFilter = 'all' | 'server' | number
export type LibraryFormatFilter = 'all' | MediaFormat

export interface OfflineNotice {
  title: string
  deviceName: string
}

interface MenuAnchor {
  top: number
  right: number
}

export function useLibraryView() {
  const route = useRoute()
  const router = useRouter()
  const mangaStore = useMangaStore()
  const uploadStore = useUploadStore()
  const folderStore = useFolderStore()
  const auth = useAuthStore()
  const deviceStore = useDeviceStore()
  const localLibrary = computed(() => auth.user?.lan === true)

  const searchQuery = ref('')
  const sourceFilter = ref<LibrarySourceFilter>('all')
  const formatFilter = ref<LibraryFormatFilter>('all')
  const devices = computed(() => deviceStore.devices)
  const offlineNotice = ref<OfflineNotice | null>(null)
  const scrollContainer = ref<HTMLElement | null>(null)
  const actionError = ref<string | null>(null)
  const actionPending = ref(false)

  async function performAction(action: () => Promise<void>) {
    if (actionPending.value) return
    actionPending.value = true
    actionError.value = null
    try {
      await action()
    } catch (error) {
      actionError.value = error instanceof Error ? error.message : 'Unable to complete this action.'
    } finally {
      actionPending.value = false
    }
  }
  const showActionDialog = ref(false)
  const showUploadDialog = ref(false)
  const showFolderDialog = ref(false)
  const showRenameFolderDialog = ref(false)
  const showDeleteFolderDialog = ref(false)
  const showMoveDialog = ref(false)
  const showTransfersPanel = computed(() => uploadStore.panelOpen)
  const newFolderInputRef = ref<HTMLInputElement | null>(null)
  const renameFolderInputRef = ref<HTMLInputElement | null>(null)
  const newFolderName = ref('')
  const renameFolderName = ref('')
  const renamingFolder = ref<Folder | null>(null)
  const deletingFolder = ref<Folder | null>(null)
  const deletingMedia = ref<MangaRow | null>(null)
  const deleteDialogAnchor = ref<MenuAnchor | null>(null)
  const pendingMoveItem = ref<MangaRow | null>(null)
  const pendingMoveFolder = ref<Folder | null>(null)
  const pendingMoveExcludedIds = ref<Set<number>>(new Set())
  const expandedBreadcrumbs = ref<Set<string>>(new Set())

  const currentFolderId = computed(() => {
    const folder = route.query.folder
    if (typeof folder !== 'string') return null

    const id = Number(folder)
    if (Number.isInteger(id) && id !== 0) return id

    return folderStore.allFolders.find((item) => folderSlug(item) === folder)?.id ?? -1
  })

  function matchesSourceFilter(item: MangaRow, filter: LibrarySourceFilter): boolean {
    if (filter === 'all') return true
    if (filter === 'server') {
      if (!item.sources?.length) return item.id > 0
      return item.sources.some((s) => s.type === 'server')
    }
    return Boolean(item.sources?.some((s) => s.type === 'device' && s.deviceId === filter))
  }

  const sourceCounts = computed(() => {
    let server = 0
    const byDevice = new Map<number, number>()
    for (const item of mangaStore.items) {
      if (!item.sources?.length) {
        if (item.id > 0) server++
        continue
      }
      if (item.sources.some((s) => s.type === 'server')) server++
      for (const s of item.sources) {
        if (s.type === 'device' && s.deviceId != null) {
          byDevice.set(s.deviceId, (byDevice.get(s.deviceId) ?? 0) + 1)
        }
      }
    }
    return { all: mangaStore.items.length, server, byDevice }
  })

  const activeSourceLabel = computed(() => {
    if (sourceFilter.value === 'all') return 'All sources'
    if (sourceFilter.value === 'server') return 'Server'
    return devices.value.find((d) => d.id === sourceFilter.value)?.name ?? 'Selected device'
  })

  const sourceFilteredItems = computed(() =>
    mangaStore.items.filter((item) => matchesSourceFilter(item, sourceFilter.value)),
  )

  const formatCounts = computed(() => {
    const counts = { all: 0, cbz: 0, epub: 0, pdf: 0 }
    for (const item of sourceFilteredItems.value) {
      counts.all++
      counts[getMediaFormat(item)]++
    }
    return counts
  })

  const visibleFilteredItems = computed(() => {
    if (formatFilter.value === 'all') return sourceFilteredItems.value
    return sourceFilteredItems.value.filter((item) => getMediaFormat(item) === formatFilter.value)
  })

  const folderManga = computed(() =>
    visibleFilteredItems.value.filter((item) => item.folderId === currentFolderId.value),
  )

  const filteredManga = computed(() =>
    folderManga.value.filter((item) => matchesMangaSearch(item, searchQuery.value)),
  )
  const totalMedia = computed(() => folderManga.value.length)

  const currentFolder = computed(() => folderStore.path.at(-1))
  const folderCoverChapters = computed(() =>
    selectFolderCoverChapters(visibleFilteredItems.value, folderStore.allFolders),
  )

  const folderStatusMap = computed(() => {
    const parentById = new Map<number, number | null>()
    for (const f of folderStore.allFolders) {
      parentById.set(f.id, f.parentId)
    }
    const status = new Map<number, { hasOnline: boolean; hasAny: boolean; deviceName?: string }>()
    for (const item of visibleFilteredItems.value) {
      let fid = item.folderId
      while (fid !== null) {
        const entry = status.get(fid) ?? { hasOnline: false, hasAny: false }
        entry.hasAny = true
        if (item.online !== false) entry.hasOnline = true
        if (!entry.deviceName && item.id < 0 && item.deviceName) {
          entry.deviceName = item.deviceName
        }
        status.set(fid, entry)
        fid = parentById.get(fid) ?? null
      }
    }
    return status
  })

  const filteredFolders = computed(() => {
    const q = searchQuery.value.trim().toLowerCase()
    const base = folderStore.folders.filter((folder) => folder.name.toLowerCase().includes(q))
    if (sourceFilter.value === 'all' && formatFilter.value === 'all') return base
    return base.filter((folder) => folderStatusMap.value.get(folder.id)?.hasAny)
  })

  function clearFilters() {
    searchQuery.value = ''
    sourceFilter.value = 'all'
    formatFilter.value = 'all'
  }

  function dismissOfflineNotice() {
    offlineNotice.value = null
  }

  const hasVisibleMedia = computed(() => filteredManga.value.length > 0)

  watch(
    currentFolderId,
    async (folderId) => {
      await folderStore.fetchChildren(folderId)
      await nextTick()
      if (scrollContainer.value) scrollContainer.value.scrollTop = 0
    },
    { immediate: true },
  )

  watch(showFolderDialog, async (isOpen) => {
    if (!isOpen) return

    await nextTick()
    newFolderInputRef.value?.focus()
  })

  watch(showRenameFolderDialog, async (isOpen) => {
    if (!isOpen) return
    await nextTick()
    renameFolderInputRef.value?.focus()
    renameFolderInputRef.value?.select()
  })

  watch(
    () => deviceStore.catalogVersion,
    (version) => {
      if (version <= 0 || localLibrary.value) return
      void mangaStore.fetchLibrary(true)
      void folderStore.fetchAll().catch(() => {})
      void folderStore.fetchChildren(currentFolderId.value, true)
    },
  )

  watch(
    () => uploadStore.lastCompletedAt,
    (ts) => {
      if (ts > 0 && !localLibrary.value) refreshAfterUpload()
    },
  )

  onMounted(() => {
    uploadStore.setOnComplete(refreshAfterUpload)
    mangaStore.fetchLibrary()
    void folderStore.fetchAll().catch(() => {})
    if (!localLibrary.value) {
      uploadStore.fetchPendingTransfers()
      void deviceStore.fetchDevices(true).catch(() => {})
      void probeLocalBridge()
    }
    window.addEventListener('keydown', handleGlobalKeydown)
  })

  onBeforeUnmount(() => {
    uploadStore.setOnComplete(null)
    window.removeEventListener('keydown', handleGlobalKeydown)
  })

  function openManga(manga: MangaRow) {
    if (manga.online === false) {
      offlineNotice.value = {
        title: manga.title || manga.fileName,
        deviceName: manga.deviceName || 'its synced device',
      }
      return
    }
    offlineNotice.value = null
    actionError.value = null
    router.push({
      path: '/reader',
      query: {
        manga: manga.id,
        page: manga.currentPage || 0,
        total: manga.pageCount,
        format: getMediaFormat(manga),
      },
    })
  }

  function openFolder(folder: Folder) {
    clearFilters()
    router.push({ path: '/library', query: { folder: String(folder.id) } })
  }

  function openRoot() {
    clearFilters()
    router.push({ path: '/library' })
  }

  async function createFolder(name: string) {
    const trimmedName = name.trim()
    if (!trimmedName) return

    await folderStore.createFolder(trimmedName, currentFolderId.value)
  }

  function renameFolder(folder: Folder) {
    closeFloatingDialogs()
    actionError.value = null
    renamingFolder.value = folder
    renameFolderName.value = folder.name
    showRenameFolderDialog.value = true
  }

  function moveFolder(folder: Folder) {
    void openMoveDialog(null, folder)
  }

  function deleteFolder(folder: Folder, anchor: MenuAnchor) {
    openDeleteDialog(folder, null, anchor)
  }

  function folderName(folder: Folder) {
    return folderPath(folder)
      .map((item) => item.name)
      .join(' / ')
  }

  function folderPath(folder: Folder) {
    const byId = new Map(folderStore.allFolders.map((item) => [item.id, item]))
    const path: Folder[] = []
    let current: Folder | undefined = folder

    while (current) {
      path.unshift(current)
      current = current.parentId ? byId.get(current.parentId) : undefined
    }

    return path
  }

  const moveDestinationOptions = computed(() => {
    const currentDestinationId =
      pendingMoveFolder.value?.parentId ?? pendingMoveItem.value?.folderId ?? null
    const folderOptions = folderStore.allFolders
      .filter((folder) => !pendingMoveExcludedIds.value.has(folder.id))
      .map((folder) => ({ id: folder.id as number | null, folder }))

    return [{ id: null as number | null, folder: null as Folder | null }, ...folderOptions].filter(
      (option) => option.id !== currentDestinationId,
    )
  })

  const movingSubjectName = computed(() => {
    if (pendingMoveFolder.value) return pendingMoveFolder.value.name
    return pendingMoveItem.value?.title ?? ''
  })

  const deletingSubjectName = computed(() => {
    if (deletingFolder.value) return deletingFolder.value.name
    return deletingMedia.value?.title ?? ''
  })

  const deletingSubjectType = computed(() => {
    if (deletingFolder.value) return 'Folder'
    return 'Manga_Archive'
  })

  const deletingImpactText = computed(() => {
    if (deletingFolder.value) {
      return 'Deletes this folder, all subfolders, and all media inside, including progress and upload records. Source files stay on disk.'
    }

    return 'Removes its index and reading progress.'
  })

  const deleteDialogStyle = computed(() => {
    if (!deleteDialogAnchor.value) return {}

    return {
      top: `${Math.max(16, Math.min(deleteDialogAnchor.value.top, window.innerHeight - 240))}px`,
      right: `${Math.max(16, deleteDialogAnchor.value.right)}px`,
    }
  })

  function breadcrumbKey(folder: Folder | null) {
    return folder ? `folder-${folder.id}` : 'root'
  }

  function breadcrumbParts(folder: Folder | null) {
    return folder ? folderPath(folder) : []
  }

  function visibleBreadcrumbParts(folder: Folder | null) {
    const parts = breadcrumbParts(folder)
    const key = breadcrumbKey(folder)

    if (expandedBreadcrumbs.value.has(key) || parts.length <= 2) return parts
    return parts.slice(-2)
  }

  function isBreadcrumbCollapsed(folder: Folder | null) {
    return breadcrumbParts(folder).length > visibleBreadcrumbParts(folder).length
  }

  function toggleBreadcrumb(folder: Folder | null) {
    const key = breadcrumbKey(folder)
    const next = new Set(expandedBreadcrumbs.value)

    if (next.has(key)) {
      next.delete(key)
    } else {
      next.add(key)
    }

    expandedBreadcrumbs.value = next
  }

  async function openMoveDialog(item: MangaRow | null, folder: Folder | null) {
    await performAction(async () => {
      await folderStore.fetchAll()
      pendingMoveItem.value = item
      pendingMoveFolder.value = folder
      const excludedIds = new Set<number>()
      if (folder) {
        excludedIds.add(folder.id)
        let changed = true
        while (changed) {
          changed = false
          for (const item of folderStore.allFolders) {
            if (
              item.parentId !== null &&
              excludedIds.has(item.parentId) &&
              !excludedIds.has(item.id)
            ) {
              excludedIds.add(item.id)
              changed = true
            }
          }
        }
      }
      pendingMoveExcludedIds.value = excludedIds
      expandedBreadcrumbs.value = new Set()
      showMoveDialog.value = true
    })
  }

  function closeMoveDialog() {
    showMoveDialog.value = false
    pendingMoveItem.value = null
    pendingMoveFolder.value = null
    pendingMoveExcludedIds.value = new Set()
    expandedBreadcrumbs.value = new Set()
  }

  async function selectMoveDestination(folderId: number | null) {
    await performAction(async () => {
      if (pendingMoveFolder.value) {
        await folderStore.updateFolder(
          pendingMoveFolder.value.id,
          pendingMoveFolder.value.name,
          folderId,
        )
        await folderStore.fetchChildren(currentFolderId.value)
        closeMoveDialog()
        return
      }

      const item = pendingMoveItem.value
      if (!item) return

      await mangaStore.moveManga(item.id, folderId)

      await folderStore.fetchChildren(currentFolderId.value)
      closeMoveDialog()
    })
  }

  function moveMedia(item: MangaRow) {
    void openMoveDialog(item, null)
  }

  function deleteManga(item: MangaRow, anchor: MenuAnchor) {
    openDeleteDialog(null, item, anchor)
  }

  function openActionDialog() {
    showActionDialog.value = true
  }

  function closeActionDialog() {
    showActionDialog.value = false
  }

  function toggleActionDialog() {
    if (
      showActionDialog.value ||
      showUploadDialog.value ||
      showFolderDialog.value ||
      showRenameFolderDialog.value ||
      showDeleteFolderDialog.value
    ) {
      closeFloatingDialogs()
      return
    }

    openActionDialog()
  }

  function closeFloatingDialogs() {
    closeActionDialog()
    closeUploadDialog()
    closeFolderDialog()
    closeRenameFolderDialog()
    closeDeleteFolderDialog()
  }

  function closeUploadDialog() {
    showUploadDialog.value = false
  }

  function openFolderDialog() {
    actionError.value = null
    closeUploadDialog()
    closeRenameFolderDialog()
    closeDeleteFolderDialog()
    showFolderDialog.value = true
  }

  function closeFolderDialog() {
    showFolderDialog.value = false
    newFolderName.value = ''
  }

  function closeRenameFolderDialog() {
    showRenameFolderDialog.value = false
    renameFolderName.value = ''
    renamingFolder.value = null
  }

  function openDeleteDialog(folder: Folder | null, media: MangaRow | null, anchor: MenuAnchor) {
    actionError.value = null
    closeUploadDialog()
    closeFolderDialog()
    closeRenameFolderDialog()
    deletingFolder.value = folder
    deletingMedia.value = media
    deleteDialogAnchor.value = anchor
    showDeleteFolderDialog.value = true
  }

  function closeDeleteFolderDialog() {
    showDeleteFolderDialog.value = false
    deletingFolder.value = null
    deletingMedia.value = null
    deleteDialogAnchor.value = null
  }

  function openUploadDialog() {
    closeFloatingDialogs()
    uploadStore.clearRejectedItems()
    showUploadDialog.value = true
  }

  async function openFilePicker() {
    openUploadDialog()
  }

  async function createFolderFromDialog() {
    await performAction(async () => {
      await createFolder(newFolderName.value)
      closeFloatingDialogs()
    })
  }

  async function renameFolderFromDialog() {
    await performAction(async () => {
      const folder = renamingFolder.value
      const name = renameFolderName.value.trim()
      if (!folder || !name || name === folder.name) {
        closeRenameFolderDialog()
        return
      }

      await folderStore.updateFolder(folder.id, name, folder.parentId)
      await folderStore.fetchChildren(currentFolderId.value)
      closeRenameFolderDialog()
    })
  }

  async function deleteFromFolderDialog() {
    await performAction(async () => {
      if (deletingFolder.value) {
        await folderStore.deleteFolder(deletingFolder.value.id)
        await Promise.all([
          folderStore.fetchChildren(currentFolderId.value),
          folderStore.fetchAll(),
          mangaStore.fetchLibrary(),
        ])
        closeDeleteFolderDialog()
        return
      }

      if (deletingMedia.value) {
        await mangaStore.removeManga(deletingMedia.value.id)
        closeDeleteFolderDialog()
      }
    })
  }

  function openTransfersPanel() {
    uploadStore.openPanel()
  }

  function closeTransfersPanel() {
    uploadStore.closePanel()
  }

  async function handleFilesDropped(files: File[]) {
    if (!files.length) return
    const destId = currentFolderId.value && currentFolderId.value > 0 ? currentFolderId.value : null
    const result = await uploadStore.enqueue(files, destId)
    if (result.added > 0 || result.rejected > 0) {
      showUploadDialog.value = true
    } else if (result.reconnected > 0) {
      openTransfersPanel()
    }
  }

  function clearQueue() {
    void uploadStore.clearQueue()
  }

  function rejectUploadQueue() {
    clearQueue()
    closeUploadDialog()
  }

  function refreshAfterUpload() {
    void Promise.all([
      mangaStore.fetchLibrary(true),
      folderStore.fetchChildren(currentFolderId.value, true),
      folderStore.fetchAll().catch(() => {}),
    ])
  }

  function processAll() {
    closeFloatingDialogs()
    void uploadStore.processAll()
    openTransfersPanel()
  }

  function handleGlobalKeydown(event: KeyboardEvent) {
    if (event.key !== 'Escape') return

    if (
      showActionDialog.value ||
      showUploadDialog.value ||
      showFolderDialog.value ||
      showRenameFolderDialog.value ||
      showDeleteFolderDialog.value
    ) {
      closeFloatingDialogs()
    }

    if (showMoveDialog.value) {
      closeMoveDialog()
    }

    if (showTransfersPanel.value) {
      closeTransfersPanel()
    }
  }

  return {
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
    showActionDialog,
    showUploadDialog,
    showFolderDialog,
    showRenameFolderDialog,
    showDeleteFolderDialog,
    showTransfersPanel,
    showMoveDialog,
    newFolderInputRef,
    renameFolderInputRef,
    newFolderName,
    renameFolderName,
    renamingFolder,
    deletingFolder,
    deletingMedia,
    pendingMoveFolder,
    expandedBreadcrumbs,
    filteredManga,
    totalMedia,
    currentFolder,
    folderCoverChapters,
    filteredFolders,
    clearFilters,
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
    openMoveDialog,
    closeMoveDialog,
    selectMoveDestination,
    openManga,
    moveMedia,
    renameFolder,
    moveFolder,
    deleteFolder,
    deleteManga,
    openActionDialog,
    closeActionDialog,
    toggleActionDialog,
    closeFloatingDialogs,
    openFolderDialog,
    closeFolderDialog,
    closeRenameFolderDialog,
    openDeleteDialog,
    closeDeleteFolderDialog,
    openUploadDialog,
    openFilePicker,
    createFolderFromDialog,
    renameFolderFromDialog,
    deleteFromFolderDialog,
    openTransfersPanel,
    closeTransfersPanel,
    handleFilesDropped,
    clearQueue,
    rejectUploadQueue,
    processAll,
  }
}
