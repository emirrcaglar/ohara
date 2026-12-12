import { fetchJson } from './client'
import type { MangaMetadata } from '../types/api'

export const lanBridge = 'http://127.0.0.1:8786/bridge/'
export const lanBridgeHeaders = { 'X-Ohara-LAN': '1' }

export interface LANReadingHistory {
  fingerprint: string
  filename: string
  seriesTitle: string
  metadata: MangaMetadata
  pageCount: number
  displayPage?: number
  progress: { page: number; readAt: string }
}

export function fetchLANHistory() {
  return fetchJson<LANReadingHistory[]>('/api/lan/history')
}

export async function fetchLANReaderStatus() {
  const response = await fetch(`${lanBridge}status`, {
    credentials: 'omit',
    redirect: 'error',
    headers: lanBridgeHeaders,
    signal: AbortSignal.timeout(5000),
  })
  if (!response.ok) throw new Error('Could not reach Ohara on this PC.')
  return (await response.json()) as { starting: boolean; url?: string }
}

export function fetchLANChapter(fingerprint: string, signal: AbortSignal) {
  return fetchJson<{ id: number; page: number; pageCount: number }>(
    `/api/lan/resume/${encodeURIComponent(fingerprint)}`,
    { signal },
  )
}

export function createLANToken(signal?: AbortSignal) {
  return fetchJson<{ token: string }>('/api/lan/token', { method: 'POST', signal })
}

export function revokeLANToken() {
  return fetchJson<void>('/api/lan/token', { method: 'DELETE' })
}
