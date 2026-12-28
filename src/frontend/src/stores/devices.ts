import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  createDevice as createDeviceRequest,
  deleteDevice as deleteDeviceRequest,
  fetchDevices as fetchDevicesRequest,
  renameDevice as renameDeviceRequest,
  type DeviceInfo,
} from '../api/devices'
import { refreshLocalBridgeIfActive } from '../api/localBridge'
import { useUploadStore } from './upload'

export const useDeviceStore = defineStore('devices', () => {
  const devices = ref<DeviceInfo[]>([])
  const loading = ref(false)
  const hasLoaded = ref(false)
  const error = ref<string | null>(null)
  const catalogVersion = ref(0)

  let eventSource: EventSource | null = null

  const onlineCount = computed(() => devices.value.filter((d) => d.online).length)
  const totalChapters = computed(() =>
    devices.value.reduce((sum, device) => sum + device.chapterCount, 0),
  )

  async function fetchDevices(silent = false) {
    if (!silent) loading.value = true
    error.value = null
    try {
      devices.value = await fetchDevicesRequest()
      hasLoaded.value = true
      return devices.value
    } catch (e) {
      error.value = e instanceof Error ? e.message : 'Failed to load connected devices'
      throw e
    } finally {
      if (!silent) loading.value = false
    }
  }

  function connectEvents() {
    if (eventSource || typeof EventSource === 'undefined') return
    const es = new EventSource('/api/devices/events', { withCredentials: true })
    es.onmessage = (event) => {
      try {
        const parsed = JSON.parse(event.data) as { type?: string }
        if (parsed.type === 'upload') {
          void useUploadStore().fetchPendingTransfers(true)
          return
        }
        void fetchDevices(true).catch(() => {})
        if (parsed.type === 'catalog' || parsed.type === 'connected') {
          void refreshLocalBridgeIfActive()
        }
        if (parsed.type === 'catalog') {
          const uploads = useUploadStore()
          uploads.clearPendingDeviceUploads()
          void uploads.fetchPendingTransfers(true)
        }
        catalogVersion.value++
      } catch {
        // Ignore malformed keepalive or event frames.
      }
    }
    eventSource = es
  }

  function disconnectEvents() {
    if (eventSource) {
      eventSource.close()
      eventSource = null
    }
  }

  async function createDevice(name: string, signal?: AbortSignal) {
    error.value = null
    const response = await createDeviceRequest(name, signal)
    devices.value = [...devices.value, response.device]
    hasLoaded.value = true
    return response
  }

  async function renameDevice(id: number, name: string) {
    error.value = null
    await renameDeviceRequest(id, name)
    devices.value = devices.value.map((device) =>
      device.id === id ? { ...device, name: name.trim() } : device,
    )
  }

  async function deleteDevice(id: number) {
    error.value = null
    await deleteDeviceRequest(id)
    devices.value = devices.value.filter((device) => device.id !== id)
    catalogVersion.value++
  }

  function reset() {
    disconnectEvents()
    devices.value = []
    hasLoaded.value = false
    error.value = null
    catalogVersion.value = 0
  }

  return {
    devices,
    loading,
    hasLoaded,
    error,
    catalogVersion,
    onlineCount,
    totalChapters,
    fetchDevices,
    connectEvents,
    disconnectEvents,
    createDevice,
    renameDevice,
    deleteDevice,
    reset,
  }
})
