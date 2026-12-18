import { fetchJson, API_BASE } from './client'

export interface DeviceInfo {
  id: number
  name: string
  online: boolean
  chapterCount: number
  lastSeenAt: string | null
  createdAt: string
}

export interface CreateDeviceResponse {
  device: DeviceInfo
  token: string
}

export function fetchDevices(signal?: AbortSignal): Promise<DeviceInfo[]> {
  return fetchJson<DeviceInfo[]>(`${API_BASE}/devices`, { signal })
}

export function createDevice(name: string, signal?: AbortSignal): Promise<CreateDeviceResponse> {
  return fetchJson<CreateDeviceResponse>(`${API_BASE}/devices`, {
    method: 'POST',
    body: JSON.stringify({ name }),
    signal,
  })
}

export function renameDevice(id: number, name: string): Promise<void> {
  return fetchJson<void>(`${API_BASE}/devices/${id}`, {
    method: 'PATCH',
    body: JSON.stringify({ name }),
  })
}

export function deleteDevice(id: number): Promise<void> {
  return fetchJson<void>(`${API_BASE}/devices/${id}`, {
    method: 'DELETE',
  })
}
