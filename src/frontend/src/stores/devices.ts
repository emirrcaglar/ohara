import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  createDevice as createDeviceRequest,
  deleteDevice as deleteDeviceRequest,
  fetchDevices as fetchDevicesRequest,
  renameDevice as renameDeviceRequest,
  type DeviceInfo,
} from '../api/devices'

export const useDeviceStore = defineStore('devices', () => {
  const devices = ref<DeviceInfo[]>([])
  const loading = ref(false)
  const hasLoaded = ref(false)
  const error = ref<string | null>(null)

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
  }

  function reset() {
    devices.value = []
    hasLoaded.value = false
    error.value = null
  }

  return {
    devices,
    loading,
    hasLoaded,
    error,
    onlineCount,
    totalChapters,
    fetchDevices,
    createDevice,
    renameDevice,
    deleteDevice,
    reset,
  }
})
