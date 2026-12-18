import { computed, nextTick, onBeforeUnmount, ref, shallowReactive, watch, type Ref } from 'vue'
import { fetchMangaPageResponse, hasLocalChapter } from '../api/localBridge'

const SCROLL_BEHIND = 2
const SCROLL_AHEAD = 4
const MAX_CACHED_SCROLL_PAGES = 24
const MAX_CONCURRENT_PREFETCH = 2
const FAST_SCROLL_DEBOUNCE_MS = 120

interface BufferedScrollPage {
  url: string
  controller: AbortController
  src?: string
  objectUrl?: string
  done?: Promise<void>
  lastUsed: number
}

interface ReaderScrollPagesOptions {
  totalPages: Ref<number>
  currentPage: Ref<number>
  scrollReadingForManga: Ref<boolean>
  ready: Ref<boolean>
  fingerprint: Ref<string>
  getVisualPageIndex: (visualPage: number) => number
  getMobilePageSrc: (page: number) => string | undefined
  getPageUrl: (page: number) => string
  commitPage: (page: number) => void
}

export function useReaderScrollPages(options: ReaderScrollPagesOptions) {
  const mobileScrollRef = ref<HTMLElement | null>(null)
  const mobileScrollPageRefs = ref<HTMLElement[]>([])
  const bufferedPages = shallowReactive(new Map<number, BufferedScrollPage>())
  let mobileScrollObserver: IntersectionObserver | undefined
  let scrollSettleTimer: ReturnType<typeof setTimeout> | undefined
  let attachedScrollEl: HTMLElement | null = null
  let debounceTimer: ReturnType<typeof setTimeout> | undefined
  let loadGeneration = 0
  let useTick = 0
  let lastPage = options.currentPage.value
  let lastPageChangeAt = 0

  function isInScrollWindow(page: number) {
    const distance = page - options.currentPage.value
    return distance >= -SCROLL_BEHIND && distance <= SCROLL_AHEAD
  }

  function releaseScrollPage(page: number, buffered: BufferedScrollPage) {
    bufferedPages.delete(page)
    buffered.controller.abort()
    if (buffered.objectUrl) URL.revokeObjectURL(buffered.objectUrl)
  }

  function abortOutOfWindowInFlight() {
    for (const [page, buffered] of bufferedPages) {
      if (!buffered.src && (!options.scrollReadingForManga.value || !isInScrollWindow(page))) {
        releaseScrollPage(page, buffered)
      } else if (buffered.url !== options.getPageUrl(page)) {
        releaseScrollPage(page, buffered)
      }
    }
  }

  function evictOldestIfNeeded() {
    if (bufferedPages.size <= MAX_CACHED_SCROLL_PAGES) return
    const evictable = Array.from(bufferedPages.entries())
      .filter(([page, entry]) => entry.src && !isInScrollWindow(page))
      .sort((a, b) => a[1].lastUsed - b[1].lastUsed)
    while (bufferedPages.size > MAX_CACHED_SCROLL_PAGES && evictable.length > 0) {
      const next = evictable.shift()
      if (next) releaseScrollPage(next[0], next[1])
    }
  }

  function loadScrollPage(page: number): Promise<void> {
    if (page < 0 || page >= options.totalPages.value) return Promise.resolve()
    const url = options.getPageUrl(page)
    const existing = bufferedPages.get(page)
    if (existing && existing.url === url) {
      existing.lastUsed = ++useTick
      return existing.done ?? Promise.resolve()
    }
    if (existing) releaseScrollPage(page, existing)

    const buffered: BufferedScrollPage = {
      url,
      controller: new AbortController(),
      lastUsed: ++useTick,
    }
    buffered.done = (async () => {
      try {
        const response = await fetchMangaPageResponse(
          url,
          options.fingerprint.value || undefined,
          page,
          {
            signal: buffered.controller.signal,
            priority: page === options.currentPage.value ? 'high' : 'low',
          },
        )
        if (!response.ok) throw new Error('Failed to load page')
        const blob = await response.blob()
        if (bufferedPages.get(page) !== buffered) return

        const objectUrl = URL.createObjectURL(blob)
        bufferedPages.set(page, {
          ...buffered,
          src: objectUrl,
          objectUrl,
          lastUsed: ++useTick,
        })
        evictOldestIfNeeded()
      } catch (err) {
        if (bufferedPages.get(page) !== buffered) return
        if (err instanceof DOMException && err.name === 'AbortError') {
          bufferedPages.delete(page)
          return
        }
        bufferedPages.set(page, { ...buffered, src: url, lastUsed: ++useTick })
      }
    })()
    bufferedPages.set(page, buffered)
    return buffered.done
  }

  async function runScrollWindowLoad(gen: number) {
    if (!options.scrollReadingForManga.value || options.totalPages.value <= 0) return
    const target = options.currentPage.value
    if (target < 0 || target >= options.totalPages.value) return

    // Always finish the currently visible page first with full bandwidth.
    await loadScrollPage(target)
    if (gen !== loadGeneration || !options.scrollReadingForManga.value) return

    const queue: number[] = []
    for (let offset = 1; offset <= Math.max(SCROLL_AHEAD, SCROLL_BEHIND); offset++) {
      const ahead = target + offset
      const behind = target - offset
      if (offset <= SCROLL_AHEAD && ahead < options.totalPages.value) queue.push(ahead)
      if (offset <= SCROLL_BEHIND && behind >= 0) queue.push(behind)
    }

    let cursor = 0
    const worker = async () => {
      while (
        cursor < queue.length &&
        gen === loadGeneration &&
        options.scrollReadingForManga.value
      ) {
        const page = queue[cursor++]
        if (page === undefined || !isInScrollWindow(page)) continue
        await loadScrollPage(page)
      }
    }
    await Promise.all(
      Array.from({ length: Math.min(MAX_CONCURRENT_PREFETCH, queue.length) }, () => worker()),
    )
  }

  function scheduleScrollWindowLoad() {
    clearTimeout(debounceTimer)
    const gen = ++loadGeneration
    abortOutOfWindowInFlight()

    if (!options.ready.value || !options.scrollReadingForManga.value || options.totalPages.value <= 0) {
      if (!options.scrollReadingForManga.value) {
        for (const [page, buffered] of bufferedPages) releaseScrollPage(page, buffered)
      }
      return
    }

    const now = performance.now()
    const isLocal = hasLocalChapter(options.fingerprint.value)
    const fastScroll =
      !isLocal &&
      lastPageChangeAt > 0 &&
      (Math.abs(options.currentPage.value - lastPage) > 1 || now - lastPageChangeAt < 250)
    lastPage = options.currentPage.value
    lastPageChangeAt = now
    const currentBuffered = bufferedPages.get(options.currentPage.value)
    const currentAlreadyReady = Boolean(currentBuffered?.src)

    // When fast-scrolling across many pages, wait briefly for scroll to settle before fetching.
    if (fastScroll && !currentAlreadyReady) {
      debounceTimer = setTimeout(() => {
        if (gen === loadGeneration) void runScrollWindowLoad(gen)
      }, FAST_SCROLL_DEBOUNCE_MS)
      return
    }
    void runScrollWindowLoad(gen)
  }

  const mobilePages = computed(() =>
    Array.from({ length: options.totalPages.value }, (_, visualIndex) => {
      const page = options.getVisualPageIndex(visualIndex + 1)
      return {
        page,
        src: options.getMobilePageSrc(page),
      }
    }),
  )

  const mobileScrollPages = computed(() =>
    Array.from({ length: options.totalPages.value }, (_, visualIndex) => {
      const page = options.getVisualPageIndex(visualIndex + 1)
      return {
        page,
        src: bufferedPages.get(page)?.src,
      }
    }),
  )

  function markScrollPageLoaded(page: number) {
    const entry = bufferedPages.get(page)
    if (entry) entry.lastUsed = ++useTick
  }

  function setMobileScrollPageRef(el: unknown, index: number) {
    if (el instanceof HTMLElement) {
      mobileScrollPageRefs.value[index] = el
    }
  }

  function scrollToCurrentPage() {
    const visualIndex = mobileScrollPages.value.findIndex(
      (mobilePage) => mobilePage.page === options.currentPage.value,
    )
    const el = visualIndex >= 0 ? mobileScrollPageRefs.value[visualIndex] : undefined
    el?.scrollIntoView({ block: 'start' })
  }

  function syncVisibleScrollPage() {
    const container = mobileScrollRef.value
    if (!container || !options.scrollReadingForManga.value) return
    const rect = container.getBoundingClientRect()
    const midY = rect.top + rect.height / 2
    let closestPage: number | null = null
    let closestDist = Infinity
    for (const el of mobileScrollPageRefs.value) {
      if (!el) continue
      const r = el.getBoundingClientRect()
      const center = r.top + r.height / 2
      const dist = Math.abs(center - midY)
      if (dist < closestDist) {
        const p = Number(el.dataset.page)
        if (Number.isFinite(p)) {
          closestDist = dist
          closestPage = p
        }
      }
    }
    if (closestPage !== null && closestPage !== options.currentPage.value) {
      options.commitPage(closestPage)
    }
  }

  function handleScrollSettle() {
    clearTimeout(scrollSettleTimer)
    scrollSettleTimer = setTimeout(syncVisibleScrollPage, 80)
  }

  function setupMobileScrollObserver() {
    mobileScrollObserver?.disconnect()
    mobileScrollObserver = undefined
    if (attachedScrollEl) {
      attachedScrollEl.removeEventListener('scroll', handleScrollSettle)
      attachedScrollEl = null
    }

    if (!options.scrollReadingForManga.value || !mobileScrollRef.value) return

    attachedScrollEl = mobileScrollRef.value
    attachedScrollEl.addEventListener('scroll', handleScrollSettle, { passive: true })

    mobileScrollObserver = new IntersectionObserver(
      (entries) => {
        const visibleEntry = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => b.intersectionRatio - a.intersectionRatio)[0]
        const page = Number((visibleEntry?.target as HTMLElement | undefined)?.dataset.page)

        if (Number.isFinite(page) && page !== options.currentPage.value) {
          options.commitPage(page)
        }
      },
      {
        root: mobileScrollRef.value,
        threshold: [0.55],
      },
    )

    mobileScrollPageRefs.value.forEach((el) => mobileScrollObserver?.observe(el))
    scrollToCurrentPage()
  }

  watch(
    [options.scrollReadingForManga, () => mobileScrollPages.value.map((page) => page.page).join(',')],
    async () => {
      mobileScrollPageRefs.value = []
      await nextTick()
      setupMobileScrollObserver()
    },
    { immediate: true },
  )

  watch(
    [
      options.currentPage,
      options.totalPages,
      options.scrollReadingForManga,
      options.ready,
      () => options.getPageUrl(options.currentPage.value),
    ],
    scheduleScrollWindowLoad,
    { immediate: true },
  )

  onBeforeUnmount(() => {
    clearTimeout(debounceTimer)
    clearTimeout(scrollSettleTimer)
    if (attachedScrollEl) {
      attachedScrollEl.removeEventListener('scroll', handleScrollSettle)
      attachedScrollEl = null
    }
    loadGeneration++
    mobileScrollObserver?.disconnect()
    for (const [page, buffered] of bufferedPages) releaseScrollPage(page, buffered)
  })

  return {
    mobileScrollRef,
    mobileScrollPageRefs,
    mobilePages,
    mobileScrollPages,
    setMobileScrollPageRef,
    markScrollPageLoaded,
  }
}
