import { fetchJson } from './client'
import type { MangaMetadata, MediaFormat } from '../types/api'

export const lanBridge = 'http://127.0.0.1:8786/bridge/'
export const lanBridgeHeaders = { 'X-Ohara-LAN': '1' }

export interface LANReadingHistory {
  fingerprint: string
  filename: string
  seriesTitle: string
  metadata: MangaMetadata
  format?: MediaFormat
  pageCount: number
  displayPage?: number
  progress: { page: number; location?: string; readAt: string }
}

export function fetchLANHistory() {
  return fetchJson<LANReadingHistory[]>('/api/lan/history')
}

export function hideLANHistory(fingerprint: string) {
  return fetchJson<void>(`/api/lan/history/${encodeURIComponent(fingerprint)}`, {
    method: 'DELETE',
  })
}

export function fetchLANChapter(fingerprint: string, signal: AbortSignal) {
  return fetchJson<{
    id: number
    page: number
    pageCount: number
    fileExtension?: string
    format?: MediaFormat
    location?: string
  }>(`/api/lan/resume/${encodeURIComponent(fingerprint)}`, { signal })
}

export function createLANToken(signal?: AbortSignal) {
  return fetchJson<{ token: string }>('/api/lan/token', { method: 'POST', signal })
}

export function revokeLANToken() {
  return fetchJson<void>('/api/lan/token', { method: 'DELETE' })
}
