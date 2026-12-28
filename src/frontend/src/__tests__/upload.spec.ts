import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { ApiError } from '../api/client'
import * as mangaApi from '../api/manga'
import * as uploadApi from '../api/upload'
import { useUploadStore } from '../stores/upload'
import {
  formatUploadError,
  MAX_UPLOAD_BYTES,
  validateUploadFile,
} from '../utils/uploadFiles'

const memoryStore = new Map<string, unknown>()

vi.mock('../utils/uploadStorage', () => ({
  uploadStorage: {
    list: vi.fn(async (userId: number) =>
      [...memoryStore.entries()]
        .filter(([key]) => key.startsWith(`${userId}:`))
        .map(([, val]) => val),
    ),
    get: vi.fn(async (userId: number, id: string) => memoryStore.get(`${userId}:${id}`)),
    save: vi.fn(async (job: { userId: number; id: string }) => {
      memoryStore.set(`${job.userId}:${job.id}`, { ...job })
    }),
    remove: vi.fn(async (userId: number, id: string) => {
      memoryStore.delete(`${userId}:${id}`)
    }),
  },
}))

vi.mock('../api/manga', () => ({
  uploadDeviceManga: vi.fn(async () => ({ ok: true, fingerprint: '', filename: '' })),
}))

vi.mock('../api/upload', () => ({
  checkUploadNames: vi.fn(async () => []),
  listPendingUploads: vi.fn(async () => []),
  pauseUpload: vi.fn(async () => undefined),
  pauseAllUploads: vi.fn(async () => ({ ok: true, paused: 0 })),
  resumeUpload: vi.fn(async () => undefined),
  resumeAllUploads: vi.fn(async () => ({ ok: true, resumed: 0 })),
  cancelUpload: vi.fn(async () => undefined),
  cancelAllUploads: vi.fn(async () => ({ ok: true, cancelled: 0 })),
  getUploadStatus: vi.fn(async () => ({ status: 'active' })),
  completeUpload: vi.fn(async () => ({ success: true, filename: 'test.cbz', folderId: null })),
  uploadFile: vi.fn(async () => ({ success: true, filename: 'test.cbz', folderId: null })),
}))

function makeFile(name: string, size = 1024, lastModified = 1700000000000): File {
  const file = new File([new Uint8Array(Math.min(size, 64))], name, { lastModified })
  if (size !== file.size) {
    Object.defineProperty(file, 'size', { value: size })
  }
  return file
}

describe('uploadFiles helpers', () => {
  it('validates supported extensions, empty files, and max size', () => {
    expect(validateUploadFile(makeFile('book.cbz', 100))).toBeNull()
    expect(validateUploadFile(makeFile('book.EPUB', 100))).toBeNull()
    expect(validateUploadFile(makeFile('book.pdf', 100))).toBeNull()
    expect(validateUploadFile(makeFile('video.mp4', 100))).toContain('Unsupported')
    expect(validateUploadFile(makeFile('empty.pdf', 0))).toContain('empty')
    expect(validateUploadFile(makeFile('huge.cbz', MAX_UPLOAD_BYTES + 1))).toContain('5 GB')
  })

  it('formats JSON and plain-text upload errors cleanly', () => {
    expect(formatUploadError(new ApiError('{"code":"invalid_file","error":"Corrupt PDF"}', 422))).toBe(
      'Corrupt PDF',
    )
    expect(formatUploadError(new ApiError('Bad gateway\n', 502))).toBe('Bad gateway')
    expect(formatUploadError(new DOMException('bad', 'NotReadableError'))).toContain('no longer be read')
  })
})

describe('useUploadStore reliability and queue management', () => {
  beforeEach(() => {
    memoryStore.clear()
    window.localStorage.clear()
    setActivePinia(createPinia())
    vi.clearAllMocks()
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('normalizes negative folderId, rejects invalid files with reasons, and skips duplicates', async () => {
    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    const result = await store.enqueue(
      [
        makeFile('chapter1.cbz', 100),
        makeFile('chapter1.cbz', 100),
        makeFile('empty.pdf', 0),
        makeFile('notes.txt', 50),
      ],
      -20,
    )

    expect(result.added).toBe(1)
    expect(result.rejected).toBe(2)
    expect(store.draftItems).toHaveLength(1)
    expect(store.draftItems[0].folderId).toBeNull()
    expect(store.rejectedItems.map((r) => r.name)).toEqual(['empty.pdf', 'notes.txt'])
  })

  it('supports removeDraft, setDraftFolder, and skipping exists drafts on processAll', async () => {
    vi.mocked(uploadApi.checkUploadNames).mockResolvedValueOnce(['existing.cbz'])
    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    await store.enqueue(
      [makeFile('existing.cbz', 100), makeFile('keep.epub', 200), makeFile('drop.pdf', 300)],
      5,
    )
    expect(store.draftItems).toHaveLength(3)

    const dropDraft = store.draftItems.find((item) => item.name === 'drop.pdf')!
    await store.removeDraft(dropDraft.id)
    expect(store.draftItems).toHaveLength(2)

    await store.setDraftFolder(12)
    expect(store.draftItems.every((item) => item.folderId === 12)).toBe(true)

    await store.processAll()
    await vi.runAllTimersAsync()

    // Only keep.epub should have been uploaded; existing.cbz was skipped cleanly.
    expect(uploadApi.uploadFile).toHaveBeenCalledTimes(1)
    expect(vi.mocked(uploadApi.uploadFile).mock.calls[0][2]).toBe(12)
    expect(store.visibleTransfers.some((t) => t.name === 'existing.cbz')).toBe(false)
    expect(store.visibleTransfers.some((t) => t.name === 'keep.epub' && t.status === 'complete')).toBe(
      true,
    )

    await store.clearFinishedTransfers()
    expect(store.visibleTransfers).toHaveLength(0)
  })

  it('recovers once from a stale 404 uploadId session', async () => {
    let calls = 0
    vi.mocked(uploadApi.uploadFile).mockImplementation(async (_file, _profile, _folder, _onProg, onUploadId) => {
      calls++
      if (calls === 1) {
        await onUploadId?.('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')
        throw new ApiError('upload not found', 404)
      }
      await onUploadId?.('bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb')
      return { success: true, filename: 'recover.pdf', folderId: null }
    })

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    await store.enqueue([makeFile('recover.pdf', 100)], null)
    await store.processAll()
    await vi.runAllTimersAsync()

    expect(calls).toBe(2)
    expect(store.completedCount).toBe(1)
    expect(store.failedCount).toBe(0)
  })

  it('caps transient retries and moves job to failed with a clean message', async () => {
    vi.mocked(uploadApi.uploadFile).mockRejectedValue(new ApiError('Server exploded\n', 500))

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    await store.enqueue([makeFile('flaky.cbz', 100)], null)
    await store.processAll()

    for (let i = 0; i < 6; i++) {
      await vi.runAllTimersAsync()
    }

    expect(uploadApi.uploadFile).toHaveBeenCalledTimes(5)
    expect(store.failedCount).toBe(1)
    const failed = store.visibleTransfers.find((t) => t.name === 'flaky.cbz')
    expect(failed?.errorMessage).toBe('Server exploded')
  })

  it('shows the entire multi-folder device upload queue immediately and skips 409 conflicts', async () => {
    vi.mocked(mangaApi.uploadDeviceManga).mockImplementation(async (mangaId) => {
      if (mangaId === -2) {
        throw new ApiError('{"code":"already_exists","error":"Already hosted on server"}', 409)
      }
      return { ok: true, fingerprint: `fp${Math.abs(mangaId)}`, filename: '' }
    })

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    vi.mocked(uploadApi.listPendingUploads).mockResolvedValue([
      {
        uploadId: 'u1',
        filename: 'Folder A c001.cbz',
        profile: 'device:fp1',
        size: 1000,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 2,
        uploadedChunks: [0],
        uploadedCount: 1,
        status: 'active',
        complete: false,
        createdAt: '2026-12-28T00:00:00Z',
        updatedAt: '2026-12-28T00:00:01Z',
        folderId: null,
      },
      {
        uploadId: 'u3',
        filename: 'Folder B c001.cbz',
        profile: 'device:fp3',
        size: 0,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 0,
        uploadedChunks: [],
        uploadedCount: 0,
        status: 'queued',
        complete: false,
        createdAt: '2026-12-28T00:00:02Z',
        updatedAt: '2026-12-28T00:00:02Z',
        folderId: null,
      },
      {
        uploadId: 'u4',
        filename: 'Folder B c002.cbz',
        profile: 'device:fp4',
        size: 0,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 0,
        uploadedChunks: [],
        uploadedCount: 0,
        status: 'queued',
        complete: false,
        createdAt: '2026-12-28T00:00:03Z',
        updatedAt: '2026-12-28T00:00:03Z',
        folderId: null,
      },
    ])

    const batchPromise = store.uploadBatchFromDevice(
      [
        { id: -1, fingerprint: 'fp1', fileName: 'Folder A c001.cbz' },
        { id: -2, fingerprint: 'fp2', fileName: 'Folder A c002.cbz' },
        { id: -3, fingerprint: 'fp3', fileName: 'Folder B c001.cbz' },
        { id: -4, fingerprint: 'fp4', fileName: 'Folder B c002.cbz' },
      ],
      null,
    )

    // Immediately after calling batch upload, panel is open and all 4 items are visible.
    expect(store.panelOpen).toBe(true)
    expect(store.visibleTransfers).toHaveLength(4)

    const err = await batchPromise
    expect(err).toBeNull()
    expect(store.visibleTransfers.map((t) => [t.name, t.status, t.sizeInfo])).toEqual([
      ['Folder A c001.cbz', 'active', '1000 B'],
      ['Folder B c001.cbz', 'queued', undefined],
      ['Folder B c002.cbz', 'queued', undefined],
    ])
    // 1 active file at 50% + 2 queued files of unknown size (~1000 B weight each) => ~17%
    expect(store.overallProgress).toBe(17)
  })

  it('supports pauseAllTransfers, resumeAllTransfers, and cancelAllTransfers', async () => {
    const serverUploads: uploadApi.PendingUpload[] = [
      {
        uploadId: 'dev-1',
        filename: 'Remote c001.cbz',
        profile: 'device:fp-dev-1',
        size: 1000,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 2,
        uploadedChunks: [0],
        uploadedCount: 1,
        status: 'active',
        complete: false,
        createdAt: '2026-12-28T00:00:00Z',
        updatedAt: '2026-12-28T00:00:00Z',
        folderId: null,
      },
    ]
    vi.mocked(uploadApi.listPendingUploads).mockImplementation(async () => [...serverUploads])
    vi.mocked(uploadApi.pauseAllUploads).mockImplementation(async () => {
      serverUploads[0] = { ...serverUploads[0], status: 'paused' }
      return { ok: true, paused: 1 }
    })
    vi.mocked(uploadApi.resumeAllUploads).mockImplementation(async () => {
      serverUploads[0] = { ...serverUploads[0], status: 'queued' }
      return { ok: true, resumed: 1 }
    })

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    // Pause all
    expect(store.hasPausableTransfers).toBe(true)
    await store.pauseAllTransfers()
    expect(uploadApi.pauseAllUploads).toHaveBeenCalledTimes(1)
    expect(store.hasPausableTransfers).toBe(false)
    expect(store.hasResumableTransfers).toBe(true)

    // Resume all
    await store.resumeAllTransfers()
    expect(uploadApi.resumeAllUploads).toHaveBeenCalledTimes(1)
    expect(store.hasPausableTransfers).toBe(true)

    // Stop & delete all
    await store.cancelAllTransfers()
    expect(uploadApi.cancelAllUploads).toHaveBeenCalledTimes(1)
    expect(store.visibleTransfers).toHaveLength(0)
  })

  it('dispatches batch device uploads sequentially to preserve exact queue order', async () => {
    const order: number[] = []
    vi.mocked(mangaApi.uploadDeviceManga).mockImplementation(async (mangaId) => {
      order.push(mangaId)
      return { ok: true, fingerprint: `fp-${mangaId}`, filename: '' }
    })

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    await store.uploadBatchFromDevice(
      [
        { id: -10, fingerprint: 'fp--10', fileName: 'Ch 001.cbz' },
        { id: -20, fingerprint: 'fp--20', fileName: 'Ch 002.cbz' },
        { id: -30, fingerprint: 'fp--30', fileName: 'Ch 003.cbz' },
      ],
      null,
    )
    expect(order).toEqual([-10, -20, -30])
  })

  it('cycles stateful sort modes deterministically and persists selection in localStorage', async () => {
    vi.mocked(uploadApi.listPendingUploads).mockResolvedValue([
      {
        uploadId: 's1',
        filename: 'Series Ch 10.cbz',
        profile: 'device:fp-10',
        size: 1000,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 2,
        uploadedChunks: [],
        uploadedCount: 0,
        status: 'queued',
        complete: false,
        createdAt: '2026-12-28T00:00:01Z',
        updatedAt: '2026-12-28T00:00:01Z',
        folderId: null,
      },
      {
        uploadId: 's2',
        filename: 'Series Ch 2.cbz',
        profile: 'device:fp-2',
        size: 5000,
        lastModified: 0,
        chunkSize: 500,
        totalChunks: 10,
        uploadedChunks: [],
        uploadedCount: 0,
        status: 'queued',
        complete: false,
        createdAt: '2026-12-28T00:00:02Z',
        updatedAt: '2026-12-28T00:00:02Z',
        folderId: null,
      },
      {
        uploadId: 's3',
        filename: 'Active Ch 99.cbz',
        profile: 'device:fp-99',
        size: 200,
        lastModified: 0,
        chunkSize: 200,
        totalChunks: 1,
        uploadedChunks: [],
        uploadedCount: 0,
        status: 'active',
        complete: false,
        createdAt: '2026-12-28T00:00:03Z',
        updatedAt: '2026-12-28T00:00:03Z',
        folderId: null,
      },
    ])

    const store = useUploadStore()
    store.initialize(1)
    await vi.runAllTimersAsync()

    expect(store.sortMode).toBe('queue')
    expect(store.visibleTransfers.map((t) => t.name)).toEqual([
      'Active Ch 99.cbz',
      'Series Ch 10.cbz',
      'Series Ch 2.cbz',
    ])

    // name-asc (natural numeric order: Ch 2 before Ch 10; active stays pinned at top)
    store.cycleSortMode()
    expect(store.sortMode).toBe('name-asc')
    expect(store.visibleTransfers.map((t) => t.name)).toEqual([
      'Active Ch 99.cbz',
      'Series Ch 2.cbz',
      'Series Ch 10.cbz',
    ])

    // name-desc
    store.cycleSortMode()
    expect(store.sortMode).toBe('name-desc')
    expect(store.visibleTransfers.map((t) => t.name)).toEqual([
      'Active Ch 99.cbz',
      'Series Ch 10.cbz',
      'Series Ch 2.cbz',
    ])

    // size-desc (active stays pinned at top)
    store.cycleSortMode()
    expect(store.sortMode).toBe('size-desc')
    expect(store.visibleTransfers.map((t) => t.name)).toEqual([
      'Active Ch 99.cbz',
      'Series Ch 2.cbz',
      'Series Ch 10.cbz',
    ])

    // Persistence across a fresh Pinia instance
    setActivePinia(createPinia())
    const reloaded = useUploadStore()
    expect(reloaded.sortMode).toBe('size-desc')

    // Wraps back to queue
    reloaded.cycleSortMode()
    expect(reloaded.sortMode).toBe('queue')
  })
})
