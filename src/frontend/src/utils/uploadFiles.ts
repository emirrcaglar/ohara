export interface UploadFileHandle {
  kind: 'file'
  getFile(): Promise<File>
  queryPermission(options: { mode: 'read' }): Promise<PermissionState>
  requestPermission?(options: { mode: 'read' }): Promise<PermissionState>
}

interface DirectoryHandleLike {
  kind: 'directory'
  values(): AsyncIterable<UploadFileHandle | DirectoryHandleLike>
}

interface WebkitEntryLike {
  isFile: boolean
  isDirectory: boolean
  file(success: (file: File) => void, error?: (err: unknown) => void): void
  createReader(): {
    readEntries(success: (entries: WebkitEntryLike[]) => void, error?: (err: unknown) => void): void
  }
}

const handles = new WeakMap<File, UploadFileHandle>()
export const uploadAcceptExtensions = ['.cbz', '.epub', '.pdf'] as const
export const uploadAccept = uploadAcceptExtensions.join(',')
export const MAX_UPLOAD_BYTES = 5 * 1024 ** 3
const MAX_DROP_DEPTH = 8
const MAX_DROP_FILES = 500

export function isSupportedUploadName(name: string): boolean {
  const lower = name.toLowerCase()
  return uploadAcceptExtensions.some((ext) => lower.endsWith(ext))
}

export function formatFileExtension(name: string): 'cbz' | 'epub' | 'pdf' {
  const lower = name.toLowerCase()
  if (lower.endsWith('.epub')) return 'epub'
  if (lower.endsWith('.pdf')) return 'pdf'
  return 'cbz'
}

export function validateUploadFile(file: File): string | null {
  if (!isSupportedUploadName(file.name)) {
    return 'Unsupported format (use CBZ, EPUB, or PDF)'
  }
  if (file.size <= 0) {
    return 'File is empty (0 B)'
  }
  if (file.size > MAX_UPLOAD_BYTES) {
    return 'File exceeds 5 GB limit'
  }
  return null
}

export function formatUploadError(error: unknown): string {
  if (error instanceof DOMException) {
    if (error.name === 'NotReadableError') {
      return 'File can no longer be read — please select it again.'
    }
    if (error.name === 'AbortError') {
      return 'Upload cancelled'
    }
  }
  if (error instanceof TypeError) {
    return navigator.onLine
      ? 'Connection interrupted — check server connection.'
      : 'You appear to be offline.'
  }
  const raw = error instanceof Error ? error.message : String(error ?? 'Upload failed')
  const trimmed = raw.trim()
  if (!trimmed) return 'Upload failed'
  if (trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed) as { error?: unknown; message?: unknown }
      if (typeof parsed.error === 'string' && parsed.error.trim()) {
        return parsed.error.trim()
      }
      if (typeof parsed.message === 'string' && parsed.message.trim()) {
        return parsed.message.trim()
      }
    } catch {
      // Fall through to plain text.
    }
  }
  return trimmed
}

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MB'
  return (bytes / 1024 ** 3).toFixed(2) + ' GB'
}

export function uploadFileHandle(file: File): UploadFileHandle | undefined {
  return handles.get(file)
}

// A picker is already an explicit selection gesture. Retain its handle where
// supported, without requesting additional or persistent permissions.
export async function selectUploadFiles(fallback: () => void): Promise<File[]> {
  const picker = (
    window as Window & {
      showOpenFilePicker?: (options: object) => Promise<UploadFileHandle[]>
    }
  ).showOpenFilePicker
  if (!window.isSecureContext || typeof picker !== 'function') {
    fallback()
    return []
  }
  try {
    const selected = await picker.call(window, {
      multiple: true,
      types: [
        {
          description: 'Books, PDFs & manga (.cbz, .epub, .pdf)',
          accept: {
            'application/vnd.comicbook+zip': ['.cbz'],
            'application/x-cbz': ['.cbz'],
            'application/epub+zip': ['.epub'],
            'application/pdf': ['.pdf'],
          },
        },
      ],
    })
    return await Promise.all(
      selected.map(async (handle) => {
        const file = await handle.getFile()
        handles.set(file, handle)
        return file
      }),
    )
  } catch (error) {
    if (!(error instanceof DOMException && error.name === 'AbortError')) fallback()
    return []
  }
}

async function collectFromDirectoryHandle(
  dir: DirectoryHandleLike,
  out: File[],
  depth: number,
): Promise<void> {
  if (depth > MAX_DROP_DEPTH || out.length >= MAX_DROP_FILES) return
  try {
    for await (const entry of dir.values()) {
      if (out.length >= MAX_DROP_FILES) return
      if (entry.kind === 'file') {
        try {
          const file = await entry.getFile()
          handles.set(file, entry)
          out.push(file)
        } catch {
          // Skip unreadable file entry.
        }
      } else if (entry.kind === 'directory') {
        await collectFromDirectoryHandle(entry, out, depth + 1)
      }
    }
  } catch {
    // Ignore unreadable directory entries.
  }
}

async function collectFromWebkitEntry(
  entry: WebkitEntryLike,
  out: File[],
  depth: number,
): Promise<void> {
  if (depth > MAX_DROP_DEPTH || out.length >= MAX_DROP_FILES) return
  if (entry.isFile) {
    await new Promise<void>((resolve) => {
      entry.file(
        (file) => {
          if (out.length < MAX_DROP_FILES) out.push(file)
          resolve()
        },
        () => resolve(),
      )
    })
    return
  }
  if (!entry.isDirectory) return
  const reader = entry.createReader()
  while (out.length < MAX_DROP_FILES) {
    const batch = await new Promise<WebkitEntryLike[]>((resolve) => {
      reader.readEntries(
        (entries) => resolve(entries),
        () => resolve([]),
      )
    })
    if (!batch.length) break
    for (const child of batch) {
      await collectFromWebkitEntry(child, out, depth + 1)
      if (out.length >= MAX_DROP_FILES) break
    }
  }
}

export async function droppedUploadFiles(data: DataTransfer | null): Promise<File[]> {
  if (!data) return []
  // Capture Files, handle promises, and webkit entries before the first await;
  // the browser releases drag data when the drop event returns.
  const entries = Array.from(data.items ?? [])
    .filter((item) => item.kind === 'file')
    .map((item) => {
      const file = item.getAsFile()
      const extended = item as DataTransferItem & {
        getAsFileSystemHandle?: () => Promise<UploadFileHandle | DirectoryHandleLike | null>
        webkitGetAsEntry?: () => WebkitEntryLike | null
      }
      const handlePromise = extended.getAsFileSystemHandle?.call(item).catch(() => null)
      const webkitEntry = extended.webkitGetAsEntry?.call(item) ?? null
      return { file, handlePromise, webkitEntry }
    })
  const fallback = Array.from(data.files ?? [])

  const collected: File[] = []
  for (const { file, handlePromise, webkitEntry } of entries) {
    if (collected.length >= MAX_DROP_FILES) break
    const resolved = handlePromise ? await handlePromise : null
    if (resolved?.kind === 'directory') {
      await collectFromDirectoryHandle(resolved, collected, 0)
      continue
    }
    if (resolved?.kind === 'file') {
      const resolvedFile = file ?? (await resolved.getFile().catch(() => null))
      if (resolvedFile) {
        handles.set(resolvedFile, resolved)
        collected.push(resolvedFile)
      }
      continue
    }
    if (webkitEntry?.isDirectory) {
      await collectFromWebkitEntry(webkitEntry, collected, 0)
      continue
    }
    if (file) {
      collected.push(file)
    }
  }

  return collected.length ? collected : fallback.slice(0, MAX_DROP_FILES)
}

export function matchesUploadFile(
  file: File,
  expected: { name: string; size: number; lastModified: number },
): boolean {
  return (
    file.name === expected.name &&
    file.size === expected.size &&
    file.lastModified === expected.lastModified
  )
}

export async function restoreUploadFile(job: {
  handle?: UploadFileHandle
  name: string
  size: number
  lastModified: number
}): Promise<{ file?: File; reason?: 'unavailable' | 'changed' }> {
  if (!job.handle) return { reason: 'unavailable' }
  try {
    // Only check existing access. Expired access waits for normal selection or a Resume click.
    if ((await job.handle.queryPermission({ mode: 'read' })) !== 'granted')
      return { reason: 'unavailable' }
    const file = await job.handle.getFile()
    if (!matchesUploadFile(file, job)) return { reason: 'changed' }
    handles.set(file, job.handle)
    return { file }
  } catch {
    return { reason: 'unavailable' }
  }
}

// Call only inside an explicit user gesture (such as clicking Resume).
export async function requestUploadFilePermission(job: {
  handle?: UploadFileHandle
  name: string
  size: number
  lastModified: number
}): Promise<{ file?: File; reason?: 'unavailable' | 'changed' }> {
  if (!job.handle || typeof job.handle.requestPermission !== 'function') {
    return restoreUploadFile(job)
  }
  try {
    const state = await job.handle.requestPermission({ mode: 'read' })
    if (state !== 'granted') return { reason: 'unavailable' }
    const file = await job.handle.getFile()
    if (!matchesUploadFile(file, job)) return { reason: 'changed' }
    handles.set(file, job.handle)
    return { file }
  } catch {
    return { reason: 'unavailable' }
  }
}
