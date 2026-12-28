export interface MangaNumber {
  whole: number
  decimal: number | null
}

export interface MangaNumberRange {
  start: MangaNumber
  end: MangaNumber | null
}

export interface MangaMetadata {
  volume: MangaNumberRange | null
  chapter: MangaNumberRange | null
  group: string
  source: string
  language: string
  revision: number | null
  isOneshot: boolean
  edition: string
}

export interface MangaRelease {
  seriesTitle: string
  fileName: string
  metadata: MangaMetadata | null
  parserVersion: string
}

export interface MangaSource {
  type: 'server' | 'device'
  deviceId?: number
  deviceName?: string
  online: boolean
}

export type MediaFormat = 'cbz' | 'epub' | 'pdf'

export function getMediaFormat(item: {
  format?: string
  fileExtension?: string
  fileName?: string
}): MediaFormat {
  const f = item.format?.toLowerCase()
  if (f === 'epub' || f === 'pdf' || f === 'cbz') return f
  const ext = (item.fileExtension || item.fileName || '').toLowerCase()
  if (ext.endsWith('.epub')) return 'epub'
  if (ext.endsWith('.pdf')) return 'pdf'
  return 'cbz'
}

export interface MangaRow extends MangaRelease {
  id: number
  folderId: number | null
  title: string
  path: string
  pageCount: number
  currentPage: number
  location?: string
  fileExtension: string
  format?: MediaFormat
  updatedAt: string | null
  hiddenFromHome?: boolean
  deviceId?: number
  deviceName?: string
  online?: boolean
  fingerprint?: string
  sources?: MangaSource[]
}

export type ChapterSummary = Pick<MangaRow, 'id' | 'title' | 'fileName' | 'metadata' | 'pageCount'> & {
  fileExtension?: string
}

export interface MangaInfo extends MangaRelease {
  chapters: ChapterSummary[]
  id: number
  folderId: number | null
  title: string
  path: string
  pageCount: number
  currentPage: number
  location?: string
  fileExtension?: string
  format?: MediaFormat
  pages: MangaPage[]
  deviceName?: string
  online?: boolean
  fingerprint?: string
}

export interface MangaPage {
  index: number
  name: string
  width: number
  height: number
}

export interface AudioRow {
  id: number
  folderId: number | null
  title: string
  artist: string
  album: string
  duration: number
  fileExtension: string
}

export interface VideoRow {
  id: number
  folderId: number | null
  title: string
  duration: number
  width: number
  height: number
  position: number
  completed: boolean
  lastError: string
  fileExtension: string
}

export interface VideoInfo {
  id: number
  folderId: number | null
  title: string
  path: string
  duration: number
  width: number
  height: number
  position: number
  completed: boolean
  lastError: string
  fileExtension: string
}

export interface VideoStateUpdate {
  duration: number
  width: number
  height: number
  position: number
  completed: boolean
  lastError: string
}

export interface Folder {
  id: number
  parentId: number | null
  name: string
  objectCount: number
}

export interface FolderListResponse {
  items: Folder[]
  path: Folder[]
}

export interface AudioLibraryResponse {
  items: AudioRow[]
  total: number
}

export interface VideoLibraryResponse {
  items: VideoRow[]
  total: number
}

export interface MangaLibraryResponse {
  items: MangaRow[]
  total: number
}

export interface LogEntry {
  time: string
  level: string
  message: string
}

export interface PlayerState {
  currentTrack: AudioRow | null
  isPlaying: boolean
  currentTime: number
  duration: number
  volume: number
  queue: AudioRow[]
}
