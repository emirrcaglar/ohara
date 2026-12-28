import { fetchJson, API_BASE } from './client'
import type { MangaLibraryResponse, MangaInfo } from '../types/api'

export async function fetchMangaLibrary(): Promise<MangaLibraryResponse> {
  return fetchJson<MangaLibraryResponse>(`${API_BASE}/manga`)
}

export function hideMangaFromHome(id: number) {
  return fetchJson<void>(`${API_BASE}/manga/${id}/history`, { method: 'DELETE' })
}

export async function fetchMangaInfo(id: number): Promise<MangaInfo> {
  return fetchJson<MangaInfo>(`${API_BASE}/manga/${id}/info`)
}

export interface SaveProgressOptions {
  location?: string
  pageCount?: number
}

export async function saveMangaProgress(
  id: number,
  page: number,
  options?: SaveProgressOptions,
): Promise<void> {
  const hasBody =
    options && (typeof options.location === 'string' || (options.pageCount && options.pageCount > 0))
  await fetchJson<void>(`${API_BASE}/manga/${id}/progress/${page}`, {
    method: 'POST',
    ...(hasBody ? { body: JSON.stringify(options) } : {}),
  })
}

export async function moveMangaToFolder(id: number, folderId: number | null): Promise<void> {
  await fetchJson<void>(`${API_BASE}/manga/${id}/folder`, {
    method: 'PUT',
    body: JSON.stringify({ folderId }),
  })
}

export async function deleteManga(id: number): Promise<void> {
  await fetchJson<void>(`${API_BASE}/manga/${id}`, {
    method: 'DELETE',
  })
}

export async function uploadDeviceManga(
  id: number,
  folderId?: number | null,
): Promise<{ ok: boolean; fingerprint: string; filename: string }> {
  return fetchJson(`${API_BASE}/manga/${id}/upload`, {
    method: 'POST',
    body: JSON.stringify({ folderId: folderId && folderId > 0 ? folderId : null }),
  })
}

export function getMangaPageUrl(id: number, page: number): string {
  // Distinguish originals from JPEG responses cached under the previous URL.
  return `${API_BASE}/manga/${id}/page/${page}?representation=original`
}

export function getMangaFileUrl(id: number): string {
  return `${API_BASE}/manga/${id}/file`
}

export function getMangaCoverUrl(id: number): string {
  return `${API_BASE}/manga/${id}/cover`
}

export async function uploadMangaCover(id: number, blob: Blob): Promise<void> {
  const response = await fetch(`${API_BASE}/manga/${id}/cover`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': blob.type || 'image/jpeg' },
    body: blob,
  })
  if (!response.ok) {
    throw new Error(`Cover upload failed (${response.status})`)
  }
}
