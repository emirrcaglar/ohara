import { inject, onBeforeUnmount, onMounted, ref, shallowReactive, watch, type Ref } from 'vue'

const PREFETCH_AHEAD = 5
const PREFETCH_BEHIND = 5
const VISIBLE_PENDING_LIMIT = 3
const VISIBLE_READY_LIMIT = 5
const READER_IDLE_MS = 500

interface BufferedPage {
  url: string
  controller: AbortController
  src?: string
  objectUrl?: string
}

export function useReaderPageLoading(
  currentPage: Ref<number>,
  totalPages: Ref<number>,
  scrollReading: Ref<boolean>,
  modeReady: Ref<boolean>,
  getPageUrl: (page: number) => string,
) {
  const onReaderIdle = inject<() => void>('onReaderIdle')
  let idleTimer: ReturnType<typeof setTimeout> | undefined
  const showPageSkeleton = ref(false)
  const isMobile = ref(window.innerWidth < 768)
  const bufferedPages = shallowReactive(new Map<number, BufferedPage>())
  // Scroll images keep their native src once assigned. Only track which elements
  // have started and which are still consuming a transfer slot.
  const scrollStarted = shallowReactive(new Set<number>())
  const scrollPending = new Set<number>()
  const loadedSources = new Set<string>()
  let skeletonTimer: ReturnType<typeof setTimeout> | undefined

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

  async function loadPage(page: number) {
    if (scrollReading.value) {
      if (!scrollStarted.has(page)) {
        scrollPending.add(page)
        scrollStarted.add(page)
      }
      return
    }
    if (bufferedPages.has(page)) return

    const buffered: BufferedPage = { url: getPageUrl(page), controller: new AbortController() }
    bufferedPages.set(page, buffered)
    try {
      // Keep nearby originals ready for display while allowing the browser's
      // private HTTP cache to serve pages evicted from this bounded buffer.
      const response = await fetch(buffered.url, {
        credentials: 'include',
        cache: 'default',
        signal: buffered.controller.signal,
        priority: page === currentPage.value ? 'high' : 'low',
      })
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
    updatePrefetchWindow()
  }

  function finishScrollPage(page: number) {
    if (scrollPending.delete(page)) updatePrefetchWindow()
  }

  function updatePrefetchWindow() {
    clearTimeout(idleTimer)
    for (const [page, buffered] of bufferedPages) {
      if (
        scrollReading.value ||
        !isPageInPrefetchWindow(page) ||
        buffered.url !== getPageUrl(page)
      ) {
        releasePage(page, buffered)
      }
    }
    if (!scrollReading.value) {
      scrollPending.clear()
      scrollStarted.clear()
    }
    if (!modeReady.value || !isPageInPrefetchWindow(currentPage.value)) return

    // Always admit the visible page, even on a jump with a full window.
    // Reuse an in-flight transfer and limit how many neighbors can compete.
    void loadPage(currentPage.value)
    // Keep capacity for the current page until it arrives. Then let the existing
    // window advance while the reader is looking at it, before the next input.
    const waiting = scrollReading.value
      ? scrollPending.has(currentPage.value)
      : !getPageSrc(currentPage.value)
    const limit = waiting ? VISIBLE_PENDING_LIMIT : VISIBLE_READY_LIMIT
    let pending = scrollReading.value
      ? scrollPending.size
      : Array.from(bufferedPages.values()).filter((entry) => !entry.src).length
    for (let offset = 1; offset <= Math.max(PREFETCH_AHEAD, PREFETCH_BEHIND); offset++) {
      for (const page of [currentPage.value + offset, currentPage.value - offset]) {
        if (pending >= limit) return
        if (!isPageInPrefetchWindow(page)) continue
        if (scrollReading.value ? scrollStarted.has(page) : bufferedPages.has(page)) continue
        void loadPage(page)
        pending++
      }
    }
    // A drained queue between two quick turns is not yet a reading pause.
    if (!pending && onReaderIdle) idleTimer = setTimeout(onReaderIdle, READER_IDLE_MS)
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
    clearTimeout(skeletonTimer)
    clearTimeout(idleTimer)
    scrollStarted.clear()
    scrollPending.clear()
    for (const [page, buffered] of bufferedPages) releasePage(page, buffered)
  }

  watch(
    [() => getPageUrl(currentPage.value), scrollReading],
    () => {
      clearTimeout(skeletonTimer)
      showPageSkeleton.value = false
      const buffered = bufferedPages.get(currentPage.value)
      const alreadyLoaded =
        buffered?.url === getPageUrl(currentPage.value) &&
        buffered.src &&
        loadedSources.has(buffered.src)
      if (!scrollReading.value && !alreadyLoaded) {
        skeletonTimer = setTimeout(() => {
          showPageSkeleton.value = true
        }, 50)
      }
    },
    { immediate: true },
  )

  watch(
    [currentPage, totalPages, scrollReading, modeReady, () => getPageUrl(currentPage.value)],
    updatePrefetchWindow,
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
    scrollStarted,
    finishScrollPage,
    onMainImageLoaded,
    showPageSkeleton,
    cleanup,
  }
}
