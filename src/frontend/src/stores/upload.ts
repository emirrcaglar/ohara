import { computed, markRaw, onScopeDispose, ref, toRaw } from 'vue'
import { defineStore } from 'pinia'
import { ApiError } from '../api/client'
import {
  cancelAllUploads,
  cancelUpload,
  checkUploadNames,
  completeUpload,
  getUploadStatus,
  listPendingUploads,
  pauseAllUploads,
  pauseUpload,
  resumeAllUploads,
  resumeUpload,
  uploadFile,
} from '../api/upload'
import { uploadDeviceManga } from '../api/manga'
import type { PendingUpload } from '../api/upload'
import { compareByNaturalText, compareNaturalText } from '../utils/naturalSort'
import {
  formatFileSize,
  formatUploadError,
  isSupportedUploadName,
  matchesUploadFile,
  requestUploadFilePermission,
  restoreUploadFile,
  uploadFileHandle,
  validateUploadFile,
} from '../utils/uploadFiles'
import { uploadStorage } from '../utils/uploadStorage'
import type { SavedUpload } from '../utils/uploadStorage'

export type TransferSortMode = 'queue' | 'name-asc' | 'name-desc' | 'size-desc'

export interface TransferItemData {
  id: string
  uploadId?: string
  fingerprint?: string
  name: string
  progress: number
  size?: number
  sizeInfo?: string
  status: 'queued' | 'active' | 'complete' | 'paused' | 'failed' | 'exists'
  finalizing?: boolean
  eta?: string
  speed?: string
  errorMessage?: string
  storagePath?: string
  needsFile?: boolean
  hasHandle?: boolean
  canResume?: boolean
  isDevice?: boolean
  folderId: number | null
  queueOrder?: number
}

export interface RejectedUploadItem {
  name: string
  reason: string
}

export interface EnqueueResult {
  added: number
  reconnected: number
  rejected: number
  existing: number
}

interface UploadJob extends Omit<SavedUpload, 'status'> {
  status: TransferItemData['status']
  file?: File
  sourceIssue?: 'unavailable' | 'changed'
  message?: string
  bytesPerSecond: number
  startedAt: number
  startingProgress: number
  retries: number
  retryAt: number
  readyToFinalize?: boolean
  staleRecovered?: boolean
}

interface PendingDeviceItem {
  id: string
  mangaId: number
  fingerprint?: string
  name: string
  folderId: number | null
  seq: number
}

const MAX_JOB_RETRIES = 5
const SORT_STORAGE_KEY = 'ohara-transfers-sort'
const TRANSFER_SORT_MODES: readonly TransferSortMode[] = [
  'queue',
  'name-asc',
  'name-desc',
  'size-desc',
]
const compareNames = compareByNaturalText<UploadJob>((item) => item.name)

function loadSortMode(): TransferSortMode {
  try {
    const raw = window.localStorage.getItem(SORT_STORAGE_KEY)
    if (raw && (TRANSFER_SORT_MODES as readonly string[]).includes(raw)) {
      return raw as TransferSortMode
    }
  } catch {
    // Storage may be unavailable.
  }
  return 'queue'
}

function saveSortMode(mode: TransferSortMode): void {
  try {
    window.localStorage.setItem(SORT_STORAGE_KEY, mode)
  } catch {
    // Storage may be unavailable.
  }
}

function normalizeFolderId(folderId: number | null | undefined): number | null {
  if (typeof folderId !== 'number' || !Number.isInteger(folderId) || folderId <= 0) return null
  return folderId
}

export const useUploadStore = defineStore('upload', () => {
  const jobs = ref<UploadJob[]>([])
  const remoteTransfers = ref<TransferItemData[]>([])
  const pendingDeviceItems = ref(new Map<string, PendingDeviceItem>())
  const loadingTransfers = ref(false)
  const transfersError = ref<string | null>(null)
  const storageNotice = ref<string | null>(null)
  const rejectedItems = ref<RejectedUploadItem[]>([])
  const processingUploads = ref(false)
  const panelOpen = ref(false)
  const sortMode = ref<TransferSortMode>(loadSortMode())
  const lastCompletedAt = ref(0)
  let userId: number | null = null
  let generation = 0
  let deviceBatchGeneration = 0
  let pendingDeviceSeq = 0
  let initialization: Promise<void> = Promise.resolve()
  let worker: Promise<void> | undefined
  let controller: AbortController | undefined
  let lockController: AbortController | undefined
  let storageAvailable = true
  let timer: number | undefined
  let writes: Promise<unknown> = Promise.resolve()
  let onCompleteCallback: (() => void) | null = null

  const queuedItems = computed(() =>
    jobs.value.filter((job) => job.confirmed && job.status === 'queued' && (job.file || job.readyToFinalize)),
  )
  const draftItems = computed(() => jobs.value.filter((job) => !job.confirmed))
  const transfers = computed(() =>
    jobs.value.filter((job) => job.confirmed && job.status !== 'queued').map(toTransfer),
  )
  function setSortMode(mode: TransferSortMode) {
    sortMode.value = mode
    saveSortMode(mode)
  }

  function cycleSortMode() {
    const index = TRANSFER_SORT_MODES.indexOf(sortMode.value)
    const next = TRANSFER_SORT_MODES[(index + 1) % TRANSFER_SORT_MODES.length]
    setSortMode(next)
  }

  const visibleTransfers = computed(() => {
    const local = jobs.value
      .filter((job) => job.confirmed)
      .map(toTransfer)
    const remote = remoteTransfers.value.filter(
      (item) => !jobs.value.some((job) => job.uploadId && job.uploadId === item.uploadId),
    )
    const optimistic: TransferItemData[] = []
    for (const item of pendingDeviceItems.value.values()) {
      const alreadySynced =
        item.fingerprint &&
        remote.some((transfer) => transfer.fingerprint === item.fingerprint)
      if (alreadySynced) continue
      optimistic.push({
        id: item.id,
        fingerprint: item.fingerprint,
        name: item.name,
        progress: 0,
        folderId: item.folderId,
        status: 'queued',
        isDevice: true,
        eta: 'Waiting in queue',
        speed: '--',
        queueOrder: item.seq,
      })
    }
    const all = [
      ...local.map((item) => ({ item, group: 0 })),
      ...remote.map((item) => ({ item, group: 1 })),
      ...optimistic.map((item) => ({ item, group: 2 })),
    ]
    const rank: Record<TransferItemData['status'], number> = {
      active: 0,
      queued: 1,
      failed: 2,
      paused: 3,
      complete: 4,
      exists: 4,
    }
    const mode = sortMode.value
    const tieBreak = (a: TransferItemData, b: TransferItemData) =>
      compareNaturalText(a.name, b.name) || a.id.localeCompare(b.id)

    all.sort((entryA, entryB) => {
      const a = entryA.item
      const b = entryB.item
      if (mode === 'queue') {
        const rankDiff = rank[a.status] - rank[b.status]
        if (rankDiff !== 0) return rankDiff
        if (entryA.group !== entryB.group) return entryA.group - entryB.group
        const orderDiff = (a.queueOrder ?? 0) - (b.queueOrder ?? 0)
        if (orderDiff !== 0) return orderDiff
        return tieBreak(a, b)
      }
      // Keep active transfers pinned at the top in non-queue sort modes.
      const activeDiff = (a.status === 'active' ? 0 : 1) - (b.status === 'active' ? 0 : 1)
      if (activeDiff !== 0) return activeDiff
      if (mode === 'name-asc') {
        return compareNaturalText(a.name, b.name) || rank[a.status] - rank[b.status] || a.id.localeCompare(b.id)
      }
      if (mode === 'name-desc') {
        return compareNaturalText(b.name, a.name) || rank[a.status] - rank[b.status] || a.id.localeCompare(b.id)
      }
      // 'size-desc': sized items descending first, then unknown-size items.
      const sizeA = a.size && a.size > 0 ? a.size : -1
      const sizeB = b.size && b.size > 0 ? b.size : -1
      if (sizeA !== sizeB) return sizeB - sizeA
      return tieBreak(a, b)
    })

    return all.map((entry) => entry.item)
  })
  const activeCount = computed(
    () => visibleTransfers.value.filter((item) => item.status === 'active').length,
  )
  const queuedCount = computed(
    () => visibleTransfers.value.filter((item) => item.status === 'queued').length,
  )
  const failedCount = computed(
    () => visibleTransfers.value.filter((item) => item.status === 'failed').length,
  )
  const completedCount = computed(
    () => visibleTransfers.value.filter((item) => item.status === 'complete').length,
  )
  const hasFinishedTransfers = computed(() =>
    jobs.value.some((job) => job.confirmed && (job.status === 'complete' || job.status === 'exists')),
  )
  const hasPausableTransfers = computed(
    () =>
      jobs.value.some((job) => job.confirmed && (job.status === 'active' || job.status === 'queued')) ||
      remoteTransfers.value.some(
        (item) => item.isDevice && (item.status === 'active' || item.status === 'queued'),
      ),
  )
  const hasResumableTransfers = computed(
    () =>
      jobs.value.some(
        (job) =>
          job.confirmed &&
          job.status === 'paused' &&
          (job.file || job.handle || job.readyToFinalize),
      ) || remoteTransfers.value.some((item) => item.isDevice && item.status === 'paused'),
  )
  const hasFailedRetryable = computed(() =>
    jobs.value.some(
      (job) =>
        job.confirmed &&
        job.status === 'failed' &&
        (job.file || job.handle || job.readyToFinalize),
    ),
  )
  const overallProgress = computed(() => {
    const inFlight = visibleTransfers.value.filter(
      (item) => item.status === 'active' || item.status === 'queued',
    )
    if (!inFlight.length) return completedCount.value > 0 ? 100 : 0
    const knownSizes = inFlight
      .map((item) => item.size ?? 0)
      .filter((size) => size > 0)
    const fallbackWeight = knownSizes.length
      ? knownSizes.reduce((sum, size) => sum + size, 0) / knownSizes.length
      : 1
    let totalWeight = 0
    let loadedWeight = 0
    for (const item of inFlight) {
      const weight = item.size && item.size > 0 ? item.size : fallbackWeight
      totalWeight += weight
      loadedWeight += (weight * item.progress) / 100
    }
    if (totalWeight <= 0) return 0
    return Math.round((loadedWeight / totalWeight) * 100)
  })
  const hasActiveTransfers = computed(() => activeCount.value > 0 || queuedCount.value > 0)
  const totalBandwidth = computed(() => {
    const bps = jobs.value.reduce((sum, job) => sum + job.bytesPerSecond, 0)
    if (bps <= 0) return '--'
    return (bps / 1024 ** 2).toFixed(2) + ' MB/s'
  })

  function openPanel() {
    panelOpen.value = true
    void fetchPendingTransfers(visibleTransfers.value.length > 0)
  }

  function closePanel() {
    panelOpen.value = false
  }

  function clearRejectedItems() {
    rejectedItems.value = []
  }

  function savedJob(job: UploadJob): SavedUpload {
    return {
      id: job.id,
      userId: job.userId,
      uploadId: job.uploadId,
      name: job.name,
      size: job.size,
      lastModified: job.lastModified,
      folderId: job.folderId,
      order: job.order,
      confirmed: job.confirmed,
      status: job.status === 'complete' ? 'queued' : job.status,
      progress: job.progress,
      handle: job.handle && toRaw(job.handle),
    }
  }

  // Serialize mutations so an older save cannot resurrect a canceled job.
  function write(operation: () => Promise<unknown>): Promise<void> {
    if (!storageAvailable) return Promise.resolve()
    const result = writes.then(operation).then(
      () => {},
      () => {
        storageAvailable = false
        storageNotice.value =
          'This browser cannot save the queue. Keep this tab open; server progress is still saved.'
      },
    )
    writes = result
    return result
  }

  function save(job: UploadJob): Promise<void> {
    const snapshot = savedJob(job)
    return write(() => uploadStorage.save(snapshot))
  }

  function forget(job: { userId: number; id: string }): Promise<void> {
    return write(() => uploadStorage.remove(job.userId, job.id))
  }

  function fromSaved(saved: SavedUpload): UploadJob {
    return {
      ...saved,
      folderId: normalizeFolderId(saved.folderId),
      handle: saved.handle && markRaw(saved.handle),
      status: saved.status === 'active' ? 'queued' : saved.status,
      bytesPerSecond: 0,
      startedAt: 0,
      startingProgress: 0,
      retries: 0,
      retryAt: 0,
    }
  }

  function initialize(nextUserId: number | null) {
    if (userId === nextUserId) return
    userId = nextUserId
    const version = ++generation
    deviceBatchGeneration++
    controller?.abort()
    lockController?.abort()
    if (timer !== undefined) window.clearTimeout(timer)
    timer = undefined
    const previousWorker = worker
    jobs.value = []
    remoteTransfers.value = []
    pendingDeviceItems.value = new Map()
    rejectedItems.value = []
    transfersError.value = null
    storageNotice.value = null
    panelOpen.value = false
    storageAvailable = true
    onCompleteCallback = null
    initialization = (async () => {
      await previousWorker
      await writes
      if (version !== generation || nextUserId === null) return
      loadingTransfers.value = true
      try {
        const saved = await uploadStorage.list(nextUserId)
        const restored = await Promise.all(
          saved
            .filter((record) => isSupportedUploadName(record.name))
            .sort((a, b) => a.order - b.order)
            .map(async (record) => {
              const job = fromSaved(record)
              if (record.status === 'exists') return job
              const source = await restoreUploadFile(record)
              job.file = source.file && markRaw(source.file)
              job.sourceIssue = source.reason
              return job
            }),
        )
        if (version !== generation) return
        jobs.value = restored
      } catch {
        if (version === generation) {
          storageAvailable = false
          storageNotice.value =
            'This browser cannot save the queue. Server progress is still saved.'
        }
      } finally {
        if (version === generation) loadingTransfers.value = false
      }
    })()
    void initialization.then(() => {
      if (version !== generation || userId === null) return
      void fetchPendingTransfers()
      startWorker()
    })
  }

  async function enqueue(files: File[], folderId: number | null = null): Promise<EnqueueResult> {
    await initialization
    const result: EnqueueResult = { added: 0, reconnected: 0, rejected: 0, existing: 0 }
    if (userId === null || files.length === 0) return result
    const version = generation
    const normalizedFolder = normalizeFolderId(folderId)

    const validFiles: File[] = []
    const nextRejected: RejectedUploadItem[] = []
    for (const file of files) {
      const reason = validateUploadFile(file)
      if (reason) {
        nextRejected.push({ name: file.name, reason })
        result.rejected++
      } else {
        validFiles.push(file)
      }
    }

    // This request contains names only. The init endpoint repeats the check
    // before any chunks are sent, including when this preflight is offline.
    const existingNames = new Set(
      validFiles.length
        ? (await checkUploadNames(validFiles.map((file) => file.name)).catch(() => [])).map((name) =>
            name.toLowerCase(),
          )
        : [],
    )
    if (version !== generation) return result
    rejectedItems.value = nextRejected

    const added: UploadJob[] = []
    for (const file of validFiles) {
      // Reconnect an interrupted source to its original destination, even when
      // the library is currently showing a different folder.
      const interrupted = jobs.value.find(
        (job) =>
          job.confirmed &&
          !['complete', 'exists'].includes(job.status) &&
          !job.file &&
          matchesUploadFile(file, job),
      )
      if (interrupted) {
        attachFile(interrupted, file)
        interrupted.status = 'queued'
        await save(interrupted)
        result.reconnected++
        continue
      }

      // Skip exact duplicate already staged as draft in this batch or earlier.
      const alreadyDraft = [...jobs.value, ...added].some(
        (job) => !job.confirmed && job.name.toLowerCase() === file.name.toLowerCase(),
      )
      if (alreadyDraft) continue

      const exists =
        existingNames.has(file.name.toLowerCase()) ||
        [...jobs.value, ...added].some(
          (job) =>
            !['complete', 'exists'].includes(job.status) &&
            job.name.toLowerCase() === file.name.toLowerCase(),
        )
      if (exists) result.existing++

      const handle = uploadFileHandle(file)
      added.push({
        id: 'local-' + Date.now() + '-' + Math.random().toString(16).slice(2),
        userId,
        name: file.name,
        size: file.size,
        lastModified: file.lastModified,
        folderId: normalizedFolder,
        order: 0,
        confirmed: false,
        status: exists ? 'exists' : 'queued',
        progress: 0,
        file: exists ? undefined : markRaw(file),
        handle: !exists && handle ? markRaw(handle) : undefined,
        bytesPerSecond: 0,
        startedAt: 0,
        startingProgress: 0,
        retries: 0,
        retryAt: 0,
      })
      result.added++
    }
    const startOrder = Math.max(-1, ...jobs.value.map((job) => job.order)) + 1
    added.sort(compareNames).forEach((job, index) => {
      job.order = startOrder + index
    })
    jobs.value.push(...added)
    await Promise.all(added.map(save))
    if (result.reconnected > 0) startWorker()
    return result
  }

  async function removeDraft(id: string) {
    const draft = jobs.value.find((job) => job.id === id && !job.confirmed)
    if (!draft) return
    jobs.value = jobs.value.filter((job) => job.id !== id)
    await forget(draft)
  }

  async function setDraftFolder(folderId: number | null) {
    const normalized = normalizeFolderId(folderId)
    const drafts = jobs.value.filter((job) => !job.confirmed)
    drafts.forEach((job) => {
      job.folderId = normalized
    })
    await Promise.all(drafts.map(save))
  }

  function attachFile(job: UploadJob, file: File) {
    const handle = uploadFileHandle(file)
    job.file = markRaw(file)
    if (handle) job.handle = markRaw(handle)
    job.sourceIssue = undefined
    job.message = undefined
    job.retries = 0
    job.retryAt = 0
    job.staleRecovered = false
    if (job.status === 'failed') job.status = 'paused'
  }

  async function reselectTransfers(files: File[]) {
    await initialization
    if (userId === null || files.length === 0) return
    const version = generation
    const matched: UploadJob[] = []
    let remoteError: string | null = null
    let pending: PendingUpload[] = []

    // Fetch server-only records once for the whole selection. Existing local
    // jobs already contain the source identity and original destination.
    if (
      remoteTransfers.value.some(
        (item) => item.needsFile && !jobs.value.some((job) => job.uploadId === item.uploadId),
      )
    ) {
      try {
        pending = await listPendingUploads()
      } catch {
        remoteError = 'Unable to check saved uploads. Try selecting their files again.'
      }
    }
    if (version !== generation) return

    for (const job of jobs.value) {
      if (job.file || job.readyToFinalize || ['complete', 'exists'].includes(job.status)) continue
      const file = files.find((file) => matchesUploadFile(file, job))
      if (!file) continue
      attachFile(job, file)
      job.confirmed = true
      job.status = 'queued'
      matched.push(job)
    }

    for (const upload of pending) {
      if (!remoteTransfers.value.some((item) => item.uploadId === upload.uploadId)) continue
      if (jobs.value.some((job) => job.uploadId === upload.uploadId)) continue
      const file = files.find((file) =>
        matchesUploadFile(file, {
          name: upload.filename,
          size: upload.size,
          lastModified: upload.lastModified,
        }),
      )
      if (!file) continue
      const job = fromSaved({
        id: 'local-' + upload.uploadId,
        userId,
        uploadId: upload.uploadId,
        name: upload.filename,
        size: upload.size,
        lastModified: upload.lastModified,
        folderId: upload.folderId,
        order: Math.max(-1, ...jobs.value.map((job) => job.order)) + 1,
        status: 'queued',
        confirmed: true,
        progress: upload.totalChunks
          ? Math.round((upload.uploadedCount / upload.totalChunks) * 100)
          : 0,
      })
      attachFile(job, file)
      jobs.value.push(job)
      matched.push(job)
    }

    if (!matched.length) {
      transfersError.value =
        remoteError ?? 'No matching files. Select the original, unchanged files to resume.'
      return
    }
    await Promise.all(matched.map(save))
    if (version !== generation) return
    transfersError.value = remoteError
    startWorker()
  }

  async function clearQueue() {
    const drafts = jobs.value.filter((job) => !job.confirmed)
    jobs.value = jobs.value.filter((job) => job.confirmed)
    rejectedItems.value = []
    await Promise.all(drafts.map(forget))
  }

  async function clearFinishedTransfers() {
    const finished = jobs.value.filter(
      (job) => job.confirmed && (job.status === 'complete' || job.status === 'exists'),
    )
    if (!finished.length) return
    const finishedIds = new Set(finished.map((job) => job.id))
    jobs.value = jobs.value.filter((job) => !finishedIds.has(job.id))
    await Promise.all(finished.map(forget))
  }

  async function retryAllFailed() {
    const failed = jobs.value.filter(
      (job) =>
        job.confirmed &&
        job.status === 'failed' &&
        (job.file || job.readyToFinalize),
    )
    for (const job of failed) {
      job.status = 'queued'
      job.message = undefined
      job.retryAt = 0
      job.retries = 0
      job.staleRecovered = false
    }
    await Promise.all(failed.map(save))
    if (failed.length) startWorker()
  }

  async function fetchPendingTransfers(silent = false) {
    await initialization
    if (userId === null) return
    const version = generation
    if (!silent) loadingTransfers.value = true
    try {
      const pending = await listPendingUploads()
      if (version === generation) {
        remoteTransfers.value = pending.map((upload, index) => pendingTransfer(upload, index))
        const nextPending = new Map(pendingDeviceItems.value)
        for (const item of remoteTransfers.value) {
          if (item.fingerprint) nextPending.delete(item.fingerprint)
        }
        pendingDeviceItems.value = nextPending
        transfersError.value = null
        for (const job of jobs.value) {
          if (['active', 'complete', 'exists'].includes(job.status)) continue
          const server = pending.find((item) => item.uploadId === job.uploadId)
          if (server) {
            job.progress = server.totalChunks
              ? Math.round((server.uploadedCount / server.totalChunks) * 100)
              : 0
            job.readyToFinalize = server.complete
            if (server.status === 'failed' && server.error) {
              job.message = formatUploadError(server.error)
            }
          } else if (job.uploadId) {
            // The last response can be lost after the server finished. Check
            // that checkpoint even when local file access has already expired.
            const result = await getUploadStatus(job.uploadId).catch(() => undefined)
            if (version !== generation) return
            if (result?.status === 'complete') await finishJob(job)
            else if (result?.status === 'cancelled') {
              jobs.value = jobs.value.filter((item) => item.id !== job.id)
              await forget(job)
            }
          }
        }
      }
    } catch (error) {
      if (version === generation) transfersError.value = formatUploadError(error)
    } finally {
      if (version === generation) {
        if (!silent) loadingTransfers.value = false
        startWorker()
      }
    }
  }

  function setPendingDeviceItem(entry: PendingDeviceItem) {
    const key = entry.fingerprint || String(entry.mangaId)
    const next = new Map(pendingDeviceItems.value)
    next.set(key, entry)
    pendingDeviceItems.value = next
  }

  function deletePendingDeviceItem(key: string) {
    if (!pendingDeviceItems.value.has(key)) return
    const next = new Map(pendingDeviceItems.value)
    next.delete(key)
    pendingDeviceItems.value = next
  }

  async function uploadFromDevice(
    mangaId: number,
    fingerprint?: string,
    folderId?: number | null,
    filename?: string,
  ) {
    const key = fingerprint || String(mangaId)
    const normalizedFolder = normalizeFolderId(folderId)
    setPendingDeviceItem({
      id: 'device-pending-' + key,
      mangaId,
      fingerprint,
      name: filename || `Chapter #${Math.abs(mangaId)}`,
      folderId: normalizedFolder,
      seq: pendingDeviceSeq++,
    })
    try {
      await uploadDeviceManga(mangaId, normalizedFolder)
      void fetchPendingTransfers(true)
    } catch (error) {
      deletePendingDeviceItem(key)
      throw error
    }
  }

  async function uploadBatchFromDevice(
    items: Array<{ id: number; fingerprint?: string; fileName?: string; title?: string }>,
    folderId: number | null,
  ): Promise<string | null> {
    if (!items.length) return null
    const normalizedFolder = normalizeFolderId(folderId)
    const queued: PendingDeviceItem[] = []
    const next = new Map(pendingDeviceItems.value)

    for (const item of items) {
      const key = item.fingerprint || String(item.id)
      const alreadyRemote =
        item.fingerprint &&
        remoteTransfers.value.some((transfer) => transfer.fingerprint === item.fingerprint)
      if (alreadyRemote || next.has(key)) continue
      const entry: PendingDeviceItem = {
        id: 'device-pending-' + key,
        mangaId: item.id,
        fingerprint: item.fingerprint,
        name: item.fileName || item.title || `Chapter #${Math.abs(item.id)}`,
        folderId: normalizedFolder,
        seq: pendingDeviceSeq++,
      }
      next.set(key, entry)
      queued.push(entry)
    }

    pendingDeviceItems.value = next
    openPanel()
    if (!queued.length) return null

    // Dispatch sequentially so server queue rows and device upload_req messages preserve exact order.
    const batchVersion = deviceBatchGeneration
    let firstError: string | null = null
    for (const entry of queued) {
      if (batchVersion !== deviceBatchGeneration) break
      const key = entry.fingerprint || String(entry.mangaId)
      try {
        await uploadDeviceManga(entry.mangaId, normalizedFolder)
      } catch (error) {
        deletePendingDeviceItem(key)
        if (!isExistingUploadError(error) && !firstError) {
          firstError = formatUploadError(error)
        }
      }
    }

    if (batchVersion === deviceBatchGeneration) {
      await fetchPendingTransfers(true)
    }
    return firstError
  }

  function deviceUploadFor(
    mangaId: number,
    fingerprint?: string,
  ): { status: TransferItemData['status']; progress: number } | undefined {
    if (fingerprint) {
      const active = remoteTransfers.value.find((item) => item.fingerprint === fingerprint)
      if (active) return { status: active.status, progress: active.progress }
      if (pendingDeviceItems.value.has(fingerprint)) return { status: 'queued', progress: 0 }
    }
    if (pendingDeviceItems.value.has(String(mangaId))) return { status: 'queued', progress: 0 }
    return undefined
  }

  function clearPendingDeviceUploads() {
    if (pendingDeviceItems.value.size > 0) pendingDeviceItems.value = new Map()
  }

  async function processAll() {
    await initialization
    const existingDrafts = jobs.value.filter((job) => !job.confirmed && job.status === 'exists')
    const waiting = jobs.value.filter((job) => !job.confirmed && job.status === 'queued')
    if (existingDrafts.length) {
      const existingIds = new Set(existingDrafts.map((job) => job.id))
      jobs.value = jobs.value.filter((job) => !existingIds.has(job.id))
      await Promise.all(existingDrafts.map(forget))
    }
    waiting.forEach((job) => {
      job.confirmed = true
    })
    rejectedItems.value = []
    await Promise.all(waiting.map(save))
    startWorker()
  }

  function startWorker() {
    if (worker || userId === null) return
    const version = generation
    processingUploads.value = true
    worker = runWorker(version)
      .catch((error) => {
        if (version === generation) transfersError.value = formatUploadError(error)
      })
      .finally(() => {
        worker = undefined
        processingUploads.value = false
        if (version === generation) scheduleResume()
      })
  }

  async function runWorker(version: number) {
    const run = async () => {
      while (version === generation) {
        const job = [...jobs.value]
          .sort((a, b) => a.order - b.order)
          .find(
            (job) =>
              job.confirmed &&
              job.status === 'queued' &&
              (job.file || job.readyToFinalize) &&
              job.retryAt <= Date.now(),
          )
        if (!job) break
        // Another tab may have finished/canceled/paused while we waited for the lock.
        try {
          await writes
          const saved = storageAvailable
            ? await uploadStorage.get(job.userId, job.id)
            : savedJob(job)
          if (version !== generation) break
          if (!saved) {
            jobs.value = jobs.value.filter((item) => item.id !== job.id)
            continue
          }
          if (['paused', 'failed', 'exists'].includes(saved.status)) {
            job.status = saved.status
            continue
          }
          job.uploadId = saved.uploadId
        } catch {
          /* Storage can be disabled; in-memory uploads still work. */
        }
        if (version !== generation) break
        await sendJob(job, version)
      }
    }
    if (navigator.locks) {
      const pendingLock = new AbortController()
      lockController = pendingLock
      try {
        await navigator.locks.request(
          'ohara-uploads-' + userId,
          { signal: pendingLock.signal },
          run,
        )
      } finally {
        if (lockController === pendingLock) lockController = undefined
      }
    } else {
      await run()
    }
  }

  async function sendJob(job: UploadJob, version: number) {
    // Only restore from a persisted handle when we don't already have an in-memory File.
    if (!job.file && job.handle && !job.readyToFinalize) {
      const source = await restoreUploadFile(job)
      if (version !== generation) return
      if (!source.file) {
        job.sourceIssue = source.reason
        job.status = 'paused'
        await save(job)
        return
      }
      job.file = markRaw(source.file)
    }
    const file = job.file
    if (!file && !job.readyToFinalize) return
    if (job.status !== 'queued' || !jobs.value.includes(job)) return

    job.status = 'active'
    job.startedAt = performance.now()
    job.startingProgress = job.progress
    job.message = undefined
    controller = new AbortController()
    const activeController = controller
    await save(job)
    let firstProgress = true
    try {
      if (job.readyToFinalize && job.uploadId) {
        job.progress = 100
        await completeUpload(job.uploadId, activeController.signal)
      } else {
        await uploadFile(
          file as File,
          '',
          normalizeFolderId(job.folderId),
          (progress) => {
            if (version !== generation || job.status !== 'active') return
            // The first callback is confirmed server progress; don't count old bytes.
            if (firstProgress) {
              job.startingProgress = progress
              job.startedAt = performance.now()
              firstProgress = false
            }
            job.progress = progress
            const seconds = (performance.now() - job.startedAt) / 1000
            job.bytesPerSecond =
              seconds > 0 && progress < 100
                ? ((Math.max(0, progress - job.startingProgress) / 100) * job.size) / seconds
                : 0
          },
          async (uploadId) => {
            job.uploadId = uploadId
            if (version === generation && !jobs.value.includes(job)) {
              await cancelUpload(uploadId).catch(() => {})
              throw new DOMException('Upload canceled', 'AbortError')
            }
            // Save the server ID before sending the first chunk.
            await save(job)
          },
          activeController.signal,
          job.uploadId,
        )
      }
      if (version !== generation || !jobs.value.includes(job)) return
      await finishJob(job)
    } catch (error) {
      if (version !== generation || !jobs.value.includes(job) || job.status !== 'active') return
      if (isExistingUploadError(error)) {
        job.status = 'exists'
        job.file = undefined
        job.handle = undefined
        job.progress = 0
        job.readyToFinalize = false
        job.message = undefined
      } else if (isStaleSessionError(error) && job.uploadId && job.file && !job.staleRecovered) {
        // Recover transparently once when the server session was discarded or changed.
        job.uploadId = undefined
        job.progress = 0
        job.readyToFinalize = false
        job.staleRecovered = true
        job.status = 'queued'
        job.retryAt = 0
        job.message = 'Restarting upload session…'
      } else if (isUnreadableFileError(error)) {
        job.file = undefined
        job.sourceIssue = 'unavailable'
        job.status = 'paused'
        job.message = 'File can no longer be read — select it again to resume.'
      } else if (isTransient(error)) {
        job.retries++
        if (job.retries >= MAX_JOB_RETRIES) {
          job.status = 'failed'
          job.message = formatUploadError(error)
        } else {
          job.retryAt = Date.now() + Math.min(30_000, 1500 * 2 ** Math.min(job.retries - 1, 5))
          job.status = 'queued'
          job.message = navigator.onLine
            ? `Connection interrupted · retrying (${job.retries}/${MAX_JOB_RETRIES})`
            : 'Waiting for connection…'
        }
      } else {
        job.status = 'failed'
        job.message = formatUploadError(error)
      }
      await save(job)
    } finally {
      job.bytesPerSecond = 0
      if (controller === activeController) controller = undefined
    }
  }

  async function finishJob(job: UploadJob) {
    job.status = 'complete'
    job.progress = 100
    job.file = undefined
    job.handle = undefined
    job.message = undefined
    job.readyToFinalize = false
    lastCompletedAt.value = Date.now()
    await forget(job)
    onCompleteCallback?.()
  }

  function scheduleResume() {
    if (timer !== undefined) window.clearTimeout(timer)
    timer = undefined
    const waiting = jobs.value.filter(
      (job) => job.confirmed && job.status === 'queued' && (job.file || job.readyToFinalize),
    )
    if (!waiting.length) return
    const delay = Math.max(0, Math.min(...waiting.map((job) => job.retryAt)) - Date.now())
    timer = window.setTimeout(() => {
      timer = undefined
      startWorker()
    }, delay)
  }

  async function pauseTransfer(id: string) {
    const job = jobs.value.find((job) => job.id === id)
    if (!job) {
      const remote = remoteTransfers.value.find((item) => item.id === id)
      if (remote?.uploadId) {
        await pauseUpload(remote.uploadId).catch(() => {})
        await fetchPendingTransfers(true)
      }
      return
    }
    if (['complete', 'exists'].includes(job.status)) return
    const wasActive = job.status === 'active'
    job.status = 'paused'
    job.message = undefined
    job.bytesPerSecond = 0
    if (wasActive) controller?.abort()
    await save(job)
    if (job.uploadId) await pauseUpload(job.uploadId).catch(() => {})
  }

  async function retryTransfer(id: string) {
    const job = jobs.value.find((job) => job.id === id)
    if (!job) {
      const remote = remoteTransfers.value.find((item) => item.id === id)
      if (remote?.isDevice && remote.uploadId) {
        try {
          transfersError.value = null
          await resumeUpload(remote.uploadId)
          await fetchPendingTransfers(true)
        } catch (error) {
          transfersError.value = formatUploadError(error)
        }
      }
      return
    }
    if (!['queued', 'paused', 'failed'].includes(job.status)) return

    if (!job.file && !job.readyToFinalize) {
      if (!job.handle) return
      const restored = await requestUploadFilePermission(job)
      if (!restored.file) {
        job.sourceIssue = restored.reason
        job.message =
          restored.reason === 'changed'
            ? 'File changed · select the original file to resume'
            : 'File access denied · select the file again'
        await save(job)
        return
      }
      attachFile(job, restored.file)
    }

    job.status = 'queued'
    job.confirmed = true
    job.message = undefined
    job.retryAt = 0
    job.retries = 0
    job.staleRecovered = false
    await save(job)
    startWorker()
  }

  async function pauseAllTransfers() {
    deviceBatchGeneration++
    if (timer !== undefined) {
      window.clearTimeout(timer)
      timer = undefined
    }
    controller?.abort()

    const localToPause = jobs.value.filter(
      (job) => job.confirmed && (job.status === 'active' || job.status === 'queued'),
    )
    for (const job of localToPause) {
      job.status = 'paused'
      job.message = undefined
      job.bytesPerSecond = 0
    }
    if (localToPause.length) {
      await Promise.all(localToPause.map(save))
    }

    const remoteToPause = remoteTransfers.value.some(
      (item) => item.isDevice && (item.status === 'active' || item.status === 'queued'),
    )
    if (remoteToPause || localToPause.some((job) => job.uploadId)) {
      await pauseAllUploads().catch((error) => {
        transfersError.value = formatUploadError(error)
      })
      await fetchPendingTransfers(true)
    }
  }

  async function resumeAllTransfers() {
    const localToResume = jobs.value.filter((job) => job.confirmed && job.status === 'paused')
    const savedJobs: UploadJob[] = []
    for (const job of localToResume) {
      if (!job.file && !job.readyToFinalize) {
        if (!job.handle) continue
        const restored = await requestUploadFilePermission(job)
        if (!restored.file) {
          job.sourceIssue = restored.reason
          job.message =
            restored.reason === 'changed'
              ? 'File changed · select the original file to resume'
              : 'File access denied · select the file again'
          savedJobs.push(job)
          continue
        }
        attachFile(job, restored.file)
      }
      job.status = 'queued'
      job.message = undefined
      job.retryAt = 0
      job.retries = 0
      job.staleRecovered = false
      savedJobs.push(job)
    }
    if (savedJobs.length) {
      await Promise.all(savedJobs.map(save))
      startWorker()
    }

    if (remoteTransfers.value.some((item) => item.isDevice && item.status === 'paused')) {
      try {
        transfersError.value = null
        await resumeAllUploads()
        await fetchPendingTransfers(true)
      } catch (error) {
        transfersError.value = formatUploadError(error)
      }
    }
  }

  async function cancelAllTransfers() {
    deviceBatchGeneration++
    if (timer !== undefined) {
      window.clearTimeout(timer)
      timer = undefined
    }
    controller?.abort()

    const localConfirmed = jobs.value.filter((job) => job.confirmed)
    jobs.value = jobs.value.filter((job) => !job.confirmed)
    pendingDeviceItems.value = new Map()
    const hadRemote = remoteTransfers.value.length > 0
    const hadLocalUploadId = localConfirmed.some((job) => Boolean(job.uploadId))
    remoteTransfers.value = []
    transfersError.value = null

    if (localConfirmed.length) {
      await Promise.all(localConfirmed.map(forget))
    }

    if (hadRemote || hadLocalUploadId) {
      try {
        await cancelAllUploads()
      } catch {
        transfersError.value =
          'Cleared from this browser. Reconnect and delete saved server uploads to discard their chunks.'
      }
    }
  }

  async function dismissTransfer(id: string) {
    const job = jobs.value.find((job) => job.id === id)
    if (job && (job.status === 'complete' || job.status === 'exists')) {
      jobs.value = jobs.value.filter((item) => item.id !== id)
      await forget(job)
      return
    }
    await cancelTransfer(id)
  }

  async function cancelTransfer(id: string) {
    for (const [key, item] of pendingDeviceItems.value.entries()) {
      if (item.id === id) {
        deletePendingDeviceItem(key)
        return
      }
    }
    const job = jobs.value.find((job) => job.id === id)
    const uploadId = job?.uploadId ?? remoteTransfers.value.find((item) => item.id === id)?.uploadId
    if (job) {
      const wasActive = job.status === 'active'
      jobs.value = jobs.value.filter((item) => item.id !== id)
      if (wasActive) controller?.abort()
      await forget(job)
    }
    if (uploadId) {
      remoteTransfers.value = remoteTransfers.value.filter((item) => item.uploadId !== uploadId)
      try {
        await cancelUpload(uploadId)
      } catch {
        transfersError.value =
          'Removed from this browser. Reconnect and cancel the saved server upload to discard its chunks.'
      }
    }
  }

  function orderedWaiting() {
    return [...jobs.value]
      .filter((job) => job.confirmed && (job.status === 'queued' || job.status === 'active'))
      .sort((a, b) => a.order - b.order)
  }

  function canMoveTransferUp(id: string) {
    if (sortMode.value !== 'queue') return false
    return orderedWaiting().findIndex((job) => job.id === id) > 0
  }
  function canMoveTransferDown(id: string) {
    if (sortMode.value !== 'queue') return false
    const queue = orderedWaiting()
    const index = queue.findIndex((job) => job.id === id)
    return index >= 0 && index < queue.length - 1
  }

  async function moveTransfer(id: string, direction: number) {
    const queue = orderedWaiting()
    const index = queue.findIndex((job) => job.id === id)
    const job = queue[index]
    const adjacent = queue[index + direction]
    if (!job || !adjacent) return
    ;[job.order, adjacent.order] = [adjacent.order, job.order]
    const active = [job, adjacent].find((item) => item.status === 'active')
    if (active) {
      active.status = 'queued'
      active.bytesPerSecond = 0
      controller?.abort()
    }
    await Promise.all([save(job), save(adjacent)])
    startWorker()
  }

  function toTransfer(job: UploadJob): TransferItemData {
    const needsFile =
      !job.file && !job.readyToFinalize && !['complete', 'exists'].includes(job.status)
    const status = needsFile && job.status !== 'failed' ? 'paused' : job.status
    const finalizing = status === 'active' && job.progress >= 100
    const remaining =
      !finalizing && job.bytesPerSecond > 0
        ? Math.ceil((job.size * (1 - job.progress / 100)) / job.bytesPerSecond)
        : 0
    return {
      id: job.id,
      uploadId: job.uploadId,
      name: job.name,
      progress: job.progress,
      size: job.size,
      folderId: job.folderId,
      queueOrder: job.order,
      status,
      finalizing,
      needsFile,
      hasHandle: Boolean(job.handle),
      sizeInfo: formatFileSize(job.size),
      errorMessage: status === 'failed' ? job.message : undefined,
      canResume:
        job.status === 'paused' ||
        job.status === 'failed' ||
        (job.status === 'queued' && !job.confirmed),
      eta: needsFile
        ? job.sourceIssue === 'changed'
          ? 'File changed · select the original'
          : job.handle
            ? 'Click Resume to grant file access'
            : 'Select the original file to continue'
        : finalizing
          ? 'Indexing into library…'
          : (job.message ??
            (status === 'paused'
              ? 'Paused'
              : status === 'queued'
                ? 'Waiting in queue'
                : remaining
                  ? formatEta(remaining)
                  : '--')),
      speed: job.bytesPerSecond > 0 ? (job.bytesPerSecond / 1024 ** 2).toFixed(2) + ' MB/s' : '--',
    }
  }

  function pendingTransfer(upload: PendingUpload, queueOrder = 0): TransferItemData {
    const isDevice = Boolean(upload.profile?.startsWith('device:'))
    const fingerprint = isDevice ? upload.profile?.slice('device:'.length) : undefined
    const progress = upload.totalChunks
      ? Math.round((upload.uploadedCount / upload.totalChunks) * 100)
      : 0
    const status: TransferItemData['status'] = isDevice
      ? upload.status === 'queued'
        ? 'queued'
        : upload.status === 'failed'
          ? 'failed'
          : upload.status === 'paused'
            ? 'paused'
            : 'active'
      : upload.status === 'failed'
        ? 'failed'
        : 'paused'
    const finalizing =
      isDevice &&
      status === 'active' &&
      (upload.status === 'assembling' || (upload.totalChunks > 0 && progress >= 100))
    return {
      id: upload.uploadId,
      uploadId: upload.uploadId,
      fingerprint,
      name: upload.filename,
      folderId: upload.folderId,
      queueOrder,
      progress,
      size: upload.size > 0 ? upload.size : undefined,
      sizeInfo: upload.size > 0 ? formatFileSize(upload.size) : undefined,
      status,
      finalizing,
      isDevice,
      needsFile: !isDevice,
      canResume: isDevice && (status === 'paused' || status === 'failed'),
      errorMessage: upload.error ? formatUploadError(upload.error) : undefined,
      eta: finalizing
        ? 'Indexing into library…'
        : status === 'failed'
          ? formatUploadError(upload.error ?? 'Upload failed')
          : isDevice
            ? status === 'queued'
              ? 'Waiting in queue'
              : upload.status === 'paused'
                ? 'Paused'
                : 'Uploading from device'
            : 'Select the original file to continue',
      speed: '--',
    }
  }

  function online() {
    for (const job of jobs.value) {
      if (job.status === 'queued') job.retryAt = 0
    }
    startWorker()
  }
  window.addEventListener('online', online)
  onScopeDispose(() => {
    initialize(null)
    window.removeEventListener('online', online)
  })

  return {
    queuedItems,
    draftItems,
    transfers,
    visibleTransfers,
    activeCount,
    queuedCount,
    failedCount,
    completedCount,
    overallProgress,
    hasFinishedTransfers,
    hasPausableTransfers,
    hasResumableTransfers,
    hasFailedRetryable,
    loadingTransfers,
    transfersError,
    storageNotice,
    processingUploads,
    rejectedItems,
    panelOpen,
    sortMode,
    setSortMode,
    cycleSortMode,
    lastCompletedAt,
    totalBandwidth,
    hasActiveTransfers,
    openPanel,
    closePanel,
    clearRejectedItems,
    initialize,
    enqueue,
    removeDraft,
    setDraftFolder,
    clearQueue,
    clearFinishedTransfers,
    retryAllFailed,
    fetchPendingTransfers,
    uploadFromDevice,
    uploadBatchFromDevice,
    deviceUploadFor,
    clearPendingDeviceUploads,
    processAll,
    pauseTransfer,
    pauseAllTransfers,
    resumeAllTransfers,
    dismissTransfer,
    cancelTransfer,
    cancelAllTransfers,
    retryTransfer,
    reselectTransfers,
    canMoveTransferUp,
    canMoveTransferDown,
    moveTransferUp: (id: string) => moveTransfer(id, -1),
    moveTransferDown: (id: string) => moveTransfer(id, 1),
    setOnComplete: (fn: (() => void) | null) => {
      onCompleteCallback = fn
    },
  }
})

function isExistingUploadError(error: unknown): boolean {
  if (!(error instanceof ApiError) || error.status !== 409) return false
  try {
    return JSON.parse(error.message).code === 'already_exists'
  } catch {
    return false
  }
}

function isStaleSessionError(error: unknown): boolean {
  if (!(error instanceof ApiError)) return false
  if (error.status === 404) return true
  if (error.status === 409 && !isExistingUploadError(error)) return true
  return false
}

function isUnreadableFileError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'NotReadableError'
}

function isTransient(error: unknown): boolean {
  const message = (error instanceof Error ? error.message : String(error ?? '')).toLowerCase()
  return (
    error instanceof TypeError ||
    (error instanceof ApiError &&
      (error.status >= 500 || error.status === 408 || error.status === 429)) ||
    message.includes('sqlite_busy') ||
    message.includes('database is locked')
  )
}

function formatEta(seconds: number): string {
  return (
    String(Math.floor(seconds / 60)).padStart(2, '0') + ':' + String(seconds % 60).padStart(2, '0')
  )
}
