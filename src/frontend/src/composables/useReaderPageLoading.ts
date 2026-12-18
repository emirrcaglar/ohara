import { onBeforeUnmount, onMounted, ref, shallowReactive, watch, type Ref } from 'vue'
import { fetchMangaPageResponse } from '../api/localBridge'

const PREFETCH_AHEAD = 5
const PREFETCH_BEHIND = 5
const MAX_CONCURRENT_PREFETCH = 2

interface BufferedPage {
  url: string
  controller: AbortController
  src?: string
  objectUrl?: string
  done?: Promise<void>
}

export function useReaderPageLoading(
  currentPage: Ref<number>,
  totalPages: Ref<number>,
  scrollReading: Ref<boolean>,
  ready: Ref<boolean>,
  fingerprint: Ref<string>,
  getPageUrl: (page: number) => string,
) {
  const showPageSkeleton = ref(false)
  const isMobile = ref(window.innerWidth < 768)
  const bufferedPages = shallowReactive(new Map<number, BufferedPage>())
  const loadedSources = new Set<string>()
  let skeletonTimer: ReturnType<typeof setTimeout> | undefined
  let prefetchGeneration = 0

  function isPageInPrefetchWindow(page: number) {
    return (
      page >= Math.max(0, currentPage.value - PREFETCH_BEHIND) &&
      page <= Math.min(totalPages.value - 1, currentPage.value + PREFETCH_AHEAD)
    )
  }

  function releasePage(page: number, buffered: BufferedPage) {
    bufferedPages.delete(page)
    buffered.controller.abort()
    if (buffered.src) loadedSources.delete(buffered.src)
    if (buffered.objectUrl) URL.revokeObjectURL(buffered.objectUrl)
  }

  function loadPage(page: number): Promise<void> {
    const existing = bufferedPages.get(page)
    if (existing) return existing.done ?? Promise.resolve()

    const buffered: BufferedPage = { url: getPageUrl(page), controller: new AbortController() }
    buffered.done = (async () => {
      try {
        // Keep nearby originals ready for display while allowing the browser's
        // private HTTP cache to serve pages evicted from this bounded buffer.
        const response = await fetchMangaPageResponse(
          buffered.url,
          fingerprint.value || undefined,
          page,
          {
            signal: buffered.controller.signal,
            priority: page === currentPage.value ? 'high' : 'low',
          },
        )
        if (!response.ok) throw new Error('Failed to load page')
        const blob = await response.blob()
        if (bufferedPages.get(page) !== buffered) return

        const objectUrl = URL.createObjectURL(blob)
        bufferedPages.set(page, { ...buffered, src: objectUrl, objectUrl })
      } catch {
        if (bufferedPages.get(page) !== buffered) return
        // Preserve normal image loading/error behavior if buffering fails.
        bufferedPages.set(page, { ...buffered, src: buffered.url })
      }
    })()
    bufferedPages.set(page, buffered)
    return buffered.done
  }

  async function updatePrefetchWindow() {
    const gen = ++prefetchGeneration
    for (const [page, buffered] of bufferedPages) {
      if (
        !ready.value ||
        scrollReading.value ||
        !isPageInPrefetchWindow(page) ||
        buffered.url !== getPageUrl(page)
      ) {
        releasePage(page, buffered)
      }
    }
    // Wait until reading-mode preference has loaded, and skip buffered fetch in scroll mode.
    if (!ready.value || scrollReading.value || !isPageInPrefetchWindow(currentPage.value)) return

    // Always finish loading the visible page first so it gets full bandwidth.
    await loadPage(currentPage.value)
    if (gen !== prefetchGeneration || scrollReading.value || !ready.value) return

    const queue: number[] = []
    for (let offset = 1; offset <= Math.max(PREFETCH_AHEAD, PREFETCH_BEHIND); offset++) {
      const ahead = currentPage.value + offset
      const behind = currentPage.value - offset
      if (isPageInPrefetchWindow(ahead)) queue.push(ahead)
      if (isPageInPrefetchWindow(behind)) queue.push(behind)
    }

    let cursor = 0
    const worker = async () => {
      while (cursor < queue.length && gen === prefetchGeneration && !scrollReading.value && ready.value) {
        const nextPage = queue[cursor++]
        if (nextPage === undefined || !isPageInPrefetchWindow(nextPage)) continue
        await loadPage(nextPage)
      }
    }
    await Promise.all(
      Array.from({ length: Math.min(MAX_CONCURRENT_PREFETCH, queue.length) }, () => worker()),
    )
  }

  function getPageSrc(page: number) {
    return bufferedPages.get(page)?.src
  }

  function updateDisplay() {
    isMobile.value = window.innerWidth < 768
  }

  function getMobilePageSrc(page: number) {
    return isMobile.value && isPageInPrefetchWindow(page) ? getPageSrc(page) : undefined
  }

  function onMainImageLoaded(page = currentPage.value) {
    const src = getPageSrc(page)
    if (src) loadedSources.add(src)
    if (page !== currentPage.value) return
    clearTimeout(skeletonTimer)
    showPageSkeleton.value = false
  }

  function cleanup() {
    prefetchGeneration++
    clearTimeout(skeletonTimer)
    for (const [page, buffered] of bufferedPages) releasePage(page, buffered)
  }

  watch(
    [() => getPageUrl(currentPage.value), scrollReading, ready],
    () => {
      clearTimeout(skeletonTimer)
      showPageSkeleton.value = false
      const buffered = bufferedPages.get(currentPage.value)
      const alreadyLoaded =
        buffered?.url === getPageUrl(currentPage.value) &&
        buffered.src &&
        loadedSources.has(buffered.src)
      if (ready.value && !scrollReading.value && !alreadyLoaded) {
        skeletonTimer = setTimeout(() => {
          showPageSkeleton.value = true
        }, 50)
      }
    },
    { immediate: true },
  )

  watch(
    [currentPage, totalPages, scrollReading, ready, () => getPageUrl(currentPage.value)],
    () => {
      void updatePrefetchWindow()
    },
    { immediate: true },
  )

  onMounted(() => window.addEventListener('resize', updateDisplay))
  onBeforeUnmount(() => {
    cleanup()
    window.removeEventListener('resize', updateDisplay)
  })

  return {
    getPageSrc,
    getMobilePageSrc,
    isPageInPrefetchWindow,
    onMainImageLoaded,
    showPageSkeleton,
    cleanup,
  }
}
