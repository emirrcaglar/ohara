import { ref } from 'vue'
import { lanBridge, lanBridgeHeaders } from './lan'
import { getMangaFileUrl } from './manga'

const POSITIVE_TTL_MS = 30_000
const NEGATIVE_TTL_MS = 60_000
const PROBE_TIMEOUT_MS = 400

interface LocalCatalogResponse {
  deviceName?: string
  fingerprints?: string[]
}

const localFingerprints = ref(new Set<string>())
const localDeviceName = ref('')
const localProbeSettled = ref(false)

let lastProbeAt = 0
let lastProbeOk = false
let inFlightProbe: Promise<boolean> | null = null

export function probeLocalBridge(force = false): Promise<boolean> {
  const now = Date.now()
  const ttl = lastProbeOk ? POSITIVE_TTL_MS : NEGATIVE_TTL_MS
  if (!force && lastProbeAt > 0 && now - lastProbeAt < ttl) {
    localProbeSettled.value = true
    return Promise.resolve(lastProbeOk)
  }
  if (inFlightProbe) return inFlightProbe

  inFlightProbe = (async () => {
    try {
      const response = await fetch(`${lanBridge}catalog`, {
        credentials: 'omit',
        redirect: 'error',
        headers: lanBridgeHeaders,
        signal: AbortSignal.timeout(PROBE_TIMEOUT_MS),
      })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = (await response.json()) as LocalCatalogResponse
      localFingerprints.value = new Set(data.fingerprints ?? [])
      localDeviceName.value = data.deviceName ?? ''
      lastProbeOk = true
      return true
    } catch {
      localFingerprints.value = new Set()
      localDeviceName.value = ''
      lastProbeOk = false
      return false
    } finally {
      lastProbeAt = Date.now()
      localProbeSettled.value = true
      inFlightProbe = null
    }
  })()

  return inFlightProbe
}

export function hasLocalChapter(fingerprint?: string): boolean {
  return Boolean(fingerprint && localFingerprints.value.has(fingerprint))
}

export function getLocalDeviceName(): string {
  return localDeviceName.value
}

export function isLocalProbeSettled(): boolean {
  return localProbeSettled.value
}

export function refreshLocalBridgeIfActive(): Promise<boolean> {
  if (!lastProbeOk) return Promise.resolve(false)
  return probeLocalBridge(true)
}

export function getLocalBridgePageUrl(fingerprint: string, page: number): string {
  return `${lanBridge}page/${encodeURIComponent(fingerprint)}/${page}`
}

export function getLocalBridgeFileUrl(fingerprint: string): string {
  return `${lanBridge}file/${encodeURIComponent(fingerprint)}`
}

export interface MediaFileSource {
  url: string
  headers?: Record<string, string>
  withCredentials: boolean
  isLocal: boolean
}

export function resolveMediaFileSource(id: number, fingerprint?: string): MediaFileSource {
  if (fingerprint && hasLocalChapter(fingerprint)) {
    return {
      url: getLocalBridgeFileUrl(fingerprint),
      headers: lanBridgeHeaders,
      withCredentials: false,
      isLocal: true,
    }
  }
  return {
    url: getMangaFileUrl(id),
    withCredentials: true,
    isLocal: false,
  }
}

export async function fetchMangaPageResponse(
  remoteUrl: string,
  fingerprint: string | undefined,
  page: number,
  options: { signal: AbortSignal; priority?: 'high' | 'low' },
): Promise<Response> {
  if (fingerprint && hasLocalChapter(fingerprint)) {
    try {
      const localResponse = await fetch(getLocalBridgePageUrl(fingerprint, page), {
        credentials: 'omit',
        redirect: 'error',
        headers: lanBridgeHeaders,
        cache: 'default',
        signal: options.signal,
        priority: options.priority,
      })
      if (localResponse.ok) return localResponse
      // Chapter may have moved or companion stopped; fall back to remote server cleanly.
      const next = new Set(localFingerprints.value)
      next.delete(fingerprint)
      localFingerprints.value = next
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') throw err
      // Companion unreachable; clear local cache for this session and fall back to remote.
      localFingerprints.value = new Set()
      lastProbeOk = false
      lastProbeAt = Date.now()
    }
  }

  return fetch(remoteUrl, {
    credentials: 'include',
    cache: 'default',
    signal: options.signal,
    priority: options.priority,
  })
}
