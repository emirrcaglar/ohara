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

export interface PairingInfo {
  code: string
  name: string
  status: 'pending' | 'approved'
}

export function fetchPairingInfo(code: string): Promise<PairingInfo> {
  return fetchJson<PairingInfo>(`${API_BASE}/devices/pair/${encodeURIComponent(code)}/info`)
}

export function approvePairing(code: string, name?: string): Promise<{ device: DeviceInfo }> {
  return fetchJson<{ device: DeviceInfo }>(
    `${API_BASE}/devices/pair/${encodeURIComponent(code)}/approve`,
    {
      method: 'POST',
      body: JSON.stringify({ name: name ?? '' }),
    },
  )
}

export function denyPairing(code: string): Promise<void> {
  return fetchJson<void>(`${API_BASE}/devices/pair/${encodeURIComponent(code)}/deny`, {
    method: 'POST',
  })
}
