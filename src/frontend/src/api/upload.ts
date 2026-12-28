import { API_BASE, ApiError, fetchJson } from './client'

export interface UploadResponse {
  success: boolean
  filename: string
  folderId: number | null
  mangaId?: number
  indexed?: boolean
  indexing?: string
}

interface ChunkedUploadInitResponse {
  uploadId: string
  chunkSize: number
  totalChunks: number
  uploadedChunks: number[]
  status: string
  resumed: boolean
  folderId: number | null
}

export interface PendingUpload {
  uploadId: string
  filename: string
  profile?: string
  size: number
  lastModified: number
  chunkSize: number
  totalChunks: number
  uploadedChunks: number[]
  uploadedCount: number
  status: 'queued' | 'active' | 'paused' | 'failed' | 'assembling'
  complete: boolean
  createdAt: string
  updatedAt: string
  folderId: number | null
  error?: string
}

interface PendingUploadsResponse {
  uploads: PendingUpload[]
}

const CHUNK_RETRY_DELAYS_MS = [600, 1500]

export async function checkUploadNames(filenames: string[]): Promise<string[]> {
  const response = await fetchJson<{ existing: string[] }>(`${API_BASE}/uploads/check`, {
    method: 'POST',
    body: JSON.stringify({ filenames }),
  })
  return response.existing
}

export async function listPendingUploads(): Promise<PendingUpload[]> {
  const response = await fetchJson<PendingUploadsResponse>(`${API_BASE}/uploads`)
  return response.uploads
}

export async function pauseUpload(uploadId: string): Promise<void> {
  await fetchJson(`${API_BASE}/uploads/${uploadId}/pause`, { method: 'POST' })
}

export async function pauseAllUploads(): Promise<{ ok: boolean; paused: number }> {
  return fetchJson(`${API_BASE}/uploads/pause-all`, { method: 'POST' })
}

export async function resumeUpload(uploadId: string): Promise<void> {
  await fetchJson(`${API_BASE}/uploads/${uploadId}/resume`, { method: 'POST' })
}

export async function resumeAllUploads(): Promise<{ ok: boolean; resumed: number }> {
  return fetchJson(`${API_BASE}/uploads/resume-all`, { method: 'POST' })
}

export async function cancelUpload(uploadId: string): Promise<void> {
  await fetchJson(`${API_BASE}/uploads/${uploadId}`, { method: 'DELETE' })
}

export async function cancelAllUploads(): Promise<{ ok: boolean; cancelled: number }> {
  return fetchJson(`${API_BASE}/uploads`, { method: 'DELETE' })
}

export async function getUploadStatus(uploadId: string): Promise<{ status: string; error?: string }> {
  return fetchJson(`${API_BASE}/uploads/${uploadId}/status`)
}

export async function completeUpload(
  uploadId: string,
  signal?: AbortSignal,
): Promise<UploadResponse> {
  return fetchJson(`${API_BASE}/uploads/${uploadId}/complete`, { method: 'POST', signal })
}

export async function uploadFile(
  file: File,
  metadataProfile: string,
  folderId: number | null,
  onProgress?: (progress: number) => void,
  onUploadId?: (uploadId: string) => void | Promise<void>,
  signal?: AbortSignal,
  existingUploadId?: string,
): Promise<UploadResponse> {
  const init = await fetchJson<ChunkedUploadInitResponse>(`${API_BASE}/uploads/init`, {
    method: 'POST',
    signal,
    body: JSON.stringify({
      filename: file.name,
      size: file.size,
      profile: metadataProfile,
      lastModified: file.lastModified,
      folderId,
      uploadId: existingUploadId,
    }),
  })

  await onUploadId?.(init.uploadId)
  if (signal?.aborted) throw new DOMException('Upload aborted', 'AbortError')
  if (init.status === 'complete') {
    onProgress?.(100)
    return { success: true, filename: file.name, folderId: init.folderId }
  }

  const totalChunks = init.totalChunks || Math.ceil(file.size / init.chunkSize)
  const uploadedChunks = new Set(init.uploadedChunks ?? [])
  let confirmedUploadedBytes = uploadedBytesForChunks(uploadedChunks, file.size, init.chunkSize)
  const emitProgress = (bytes: number) => {
    if (!onProgress) return
    const pct = Math.round((Math.min(bytes, file.size) / file.size) * 100)
    // Reserve 100% for the finalizing/indexing step after all chunks are confirmed.
    onProgress(Math.min(99, pct))
  }
  emitProgress(confirmedUploadedBytes)

  const sendChunkWithRetry = async (index: number) => {
    const start = index * init.chunkSize
    const end = Math.min(start + init.chunkSize, file.size)
    const chunk = file.slice(start, end)

    for (let attempt = 0; ; attempt++) {
      if (signal?.aborted) throw new DOMException('Upload aborted', 'AbortError')
      try {
        await uploadChunk(init.uploadId, index, chunk, signal, (chunkLoaded) => {
          emitProgress(confirmedUploadedBytes + chunkLoaded)
        })
        return chunk.size
      } catch (error) {
        if (signal?.aborted || (error instanceof DOMException && error.name === 'AbortError')) {
          throw error
        }
        // Verify the local File is still readable before retrying a chunk.
        try {
          await chunk.slice(0, 1).arrayBuffer()
        } catch {
          throw new DOMException(
            'File can no longer be read — please select it again.',
            'NotReadableError',
          )
        }
        if (attempt >= CHUNK_RETRY_DELAYS_MS.length || !isRetryableChunkError(error)) {
          throw error
        }
        await waitWithAbort(CHUNK_RETRY_DELAYS_MS[attempt], signal)
      }
    }
  }

  for (let index = 0; index < totalChunks; index++) {
    if (uploadedChunks.has(index)) continue
    const size = await sendChunkWithRetry(index)
    uploadedChunks.add(index)
    confirmedUploadedBytes += size
    emitProgress(confirmedUploadedBytes)
  }

  onProgress?.(100)
  try {
    return await completeUpload(init.uploadId, signal)
  } catch (error) {
    const missing = parseMissingChunks(error)
    if (!missing || missing.length === 0) throw error
    for (const index of missing) {
      if (index < 0 || index >= totalChunks) continue
      const size = await sendChunkWithRetry(index)
      if (!uploadedChunks.has(index)) {
        uploadedChunks.add(index)
        confirmedUploadedBytes += size
      }
    }
    onProgress?.(100)
    return completeUpload(init.uploadId, signal)
  }
}

function isRetryableChunkError(error: unknown): boolean {
  if (error instanceof TypeError) return true
  if (error instanceof ApiError) {
    if (error.status >= 500 || error.status === 408 || error.status === 429) return true
    if (error.status === 400 && error.message.toLowerCase().includes('size mismatch')) return true
  }
  return false
}

function parseMissingChunks(error: unknown): number[] | null {
  if (!(error instanceof ApiError) || error.status !== 400) return null
  try {
    const parsed = JSON.parse(error.message) as { missingChunks?: unknown }
    if (Array.isArray(parsed.missingChunks)) {
      return parsed.missingChunks.filter((n): n is number => typeof n === 'number' && Number.isInteger(n))
    }
  } catch {
    // Ignore non-JSON error body.
  }
  return null
}

function waitWithAbort(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException('Upload aborted', 'AbortError'))
      return
    }
    const timer = window.setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      window.clearTimeout(timer)
      reject(new DOMException('Upload aborted', 'AbortError'))
    }
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}

function uploadedBytesForChunks(
  uploadedChunks: Set<number>,
  fileSize: number,
  chunkSize: number,
): number {
  let bytes = 0
  for (const index of uploadedChunks) {
    const start = index * chunkSize
    const end = Math.min(start + chunkSize, fileSize)
    bytes += Math.max(end - start, 0)
  }
  return Math.min(bytes, fileSize)
}

function uploadChunk(
  uploadId: string,
  chunkIndex: number,
  chunk: Blob,
  signal: AbortSignal | undefined,
  onChunkProgress: (loaded: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()

    xhr.withCredentials = true

    const abortUpload = () => xhr.abort()
    if (signal?.aborted) {
      reject(new DOMException('Upload aborted', 'AbortError'))
      return
    }
    signal?.addEventListener('abort', abortUpload, { once: true })

    xhr.upload.addEventListener('progress', (event) => {
      onChunkProgress(event.loaded)
    })

    xhr.addEventListener('load', () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        signal?.removeEventListener('abort', abortUpload)
        resolve()
      } else {
        signal?.removeEventListener('abort', abortUpload)
        reject(
          new ApiError(xhr.responseText || `Chunk upload failed: ${xhr.statusText}`, xhr.status),
        )
      }
    })

    xhr.addEventListener('error', () => {
      signal?.removeEventListener('abort', abortUpload)
      reject(new TypeError('Connection interrupted'))
    })

    xhr.addEventListener('abort', () => {
      signal?.removeEventListener('abort', abortUpload)
      reject(new DOMException('Upload aborted', 'AbortError'))
    })

    xhr.timeout = 120_000
    xhr.addEventListener('timeout', () => {
      signal?.removeEventListener('abort', abortUpload)
      reject(new ApiError('Upload timed out', 408))
    })

    xhr.open('PUT', `${API_BASE}/uploads/${uploadId}/chunk`)
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    xhr.setRequestHeader('X-Chunk-Index', String(chunkIndex))
    xhr.send(chunk)
  })
}
