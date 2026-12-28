<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  List,
  Loader2,
  Maximize2,
  Minus,
  Moon,
  Plus,
  RefreshCw,
  SlidersHorizontal,
  Sun,
  X,
} from 'lucide-vue-next'
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import * as pdfjsLib from 'pdfjs-dist'
import type { PDFDocumentProxy, PDFPageProxy, RenderTask } from 'pdfjs-dist'
import pdfWorkerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url'
import { resolveMediaFileSource } from '../../api/localBridge'
import { getMangaCoverUrl, getMangaFileUrl, uploadMangaCover } from '../../api/manga'
import { useMangaStore } from '../../stores/manga'
import { PDF_DISPLAY_PREFS_KEY, usePreferencesStore } from '../../stores/preferences'
import { useTheme } from '../../composables/useTheme'
import FormatStamp from '../ui/FormatStamp.vue'
import DeviceUploadButton from '../ui/DeviceUploadButton.vue'

pdfjsLib.GlobalWorkerOptions.workerSrc = pdfWorkerUrl

type PdfViewMode = 'scroll' | 'paged'
type PdfPaperMode = 'original' | 'invert' | 'sepia'
type PdfZoomMode = 'fit-width' | 'fit-page' | 'custom'

interface OutlineEntry {
  title: string
  page: number | null
  depth: number
}

const props = defineProps<{
  mangaId: number
  title: string
  fileName: string
  fingerprint: string
  initialPage: number
  totalPages: number
  deviceName: string
  isLocal: boolean
  canUploadToServer: boolean
  backTo: RouteLocationRaw
}>()

interface PdfPrefs {
  viewMode: PdfViewMode
  rtlMode: boolean
  paperMode: PdfPaperMode
  zoomMode: PdfZoomMode
  customScale: number
}

const PDF_PREFS_STORAGE_KEY = 'ohara:pdf-prefs'

const route = useRoute()
const router = useRouter()
const mangaStore = useMangaStore()
const preferencesStore = usePreferencesStore()
const { isLight, toggleTheme } = useTheme()

const pdfDoc = shallowRef<PDFDocumentProxy | null>(null)
const loading = ref(true)
const error = ref('')
const numPages = ref(props.totalPages || 0)
const currentPage = ref(Math.max(0, props.initialPage || 0))
const outline = ref<OutlineEntry[]>([])

function parsePdfPrefs(raw: string | null | undefined): Partial<PdfPrefs> | null {
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as Partial<PdfPrefs>
    return parsed && typeof parsed === 'object' ? parsed : null
  } catch {
    return null
  }
}

function normalizePdfPrefs(parsed: Partial<PdfPrefs> | null, base: PdfPrefs): PdfPrefs {
  if (!parsed) return base
  return {
    viewMode:
      parsed.viewMode === 'scroll' || parsed.viewMode === 'paged' ? parsed.viewMode : base.viewMode,
    rtlMode: typeof parsed.rtlMode === 'boolean' ? parsed.rtlMode : base.rtlMode,
    paperMode:
      parsed.paperMode === 'original' || parsed.paperMode === 'invert' || parsed.paperMode === 'sepia'
        ? parsed.paperMode
        : base.paperMode,
    zoomMode:
      parsed.zoomMode === 'fit-width' || parsed.zoomMode === 'fit-page' || parsed.zoomMode === 'custom'
        ? parsed.zoomMode
        : base.zoomMode,
    customScale:
      typeof parsed.customScale === 'number' && Number.isFinite(parsed.customScale)
        ? Math.max(0.5, Math.min(3, Math.round(parsed.customScale * 100) / 100))
        : base.customScale,
  }
}

function loadLegacyPdfPrefs(): Partial<PdfPrefs> {
  try {
    const vm = localStorage.getItem('ohara:pdf-view-mode')
    const rtl = localStorage.getItem('ohara:pdf-rtl')
    const pm = localStorage.getItem('ohara:pdf-paper-mode')
    const out: Partial<PdfPrefs> = {}
    if (vm === 'scroll' || vm === 'paged') out.viewMode = vm
    if (rtl === '0' || rtl === '1') out.rtlMode = rtl === '1'
    if (pm === 'original' || pm === 'invert' || pm === 'sepia') out.paperMode = pm
    return out
  } catch {
    return {}
  }
}

function loadInitialPdfPrefs(): PdfPrefs {
  const defaults: PdfPrefs = {
    viewMode: 'scroll',
    rtlMode: false,
    paperMode: 'invert',
    zoomMode: 'fit-width',
    customScale: 1.25,
  }
  const fromServer = parsePdfPrefs(preferencesStore.getPreference(PDF_DISPLAY_PREFS_KEY))
  if (fromServer) return normalizePdfPrefs(fromServer, defaults)
  try {
    const fromLocal = parsePdfPrefs(localStorage.getItem(PDF_PREFS_STORAGE_KEY))
    if (fromLocal) return normalizePdfPrefs(fromLocal, defaults)
  } catch {}
  return normalizePdfPrefs(loadLegacyPdfPrefs(), defaults)
}

const initialPdfPrefs = loadInitialPdfPrefs()
const viewMode = ref<PdfViewMode>(initialPdfPrefs.viewMode)
const rtlMode = ref(initialPdfPrefs.rtlMode)
const paperMode = ref<PdfPaperMode>(initialPdfPrefs.paperMode)
const zoomMode = ref<PdfZoomMode>(initialPdfPrefs.zoomMode)
const customScale = ref(initialPdfPrefs.customScale)
const renderedScale = ref(initialPdfPrefs.customScale)

const hudVisible = ref(true)
const hudHovered = ref(false)
const showSettings = ref(false)
const showToc = ref(false)
const uploadError = ref('')

const containerRef = ref<HTMLElement | null>(null)
const scrollContainerRef = ref<HTMLElement | null>(null)
const pagedCanvasRef = ref<HTMLCanvasElement | null>(null)
const pagedTextLayerRef = ref<HTMLElement | null>(null)
const scrollPageEls = new Map<number, HTMLElement>()
const scrollCanvasEls = new Map<number, HTMLCanvasElement>()
const scrollTextEls = new Map<number, HTMLElement>()
const renderedPages = new Set<number>()
const activeRenderTasks = new Map<number, RenderTask>()

const defaultAspect = ref(1.414) // A4 height/width fallback
const pageAspects = ref<Record<number, number>>({})
const containerWidth = ref(900)
const containerHeight = ref(800)

let hudTimer: ReturnType<typeof setTimeout> | undefined
let saveTimer: ReturnType<typeof setTimeout> | undefined
let prefsSaveTimer: ReturnType<typeof setTimeout> | undefined
let pendingPrefsPayload: string | null = null
let userModifiedPrefs = false
let lastSavedPage = -1
let lastSavedCount = 0
let resizeObserver: ResizeObserver | undefined
let scrollObserver: IntersectionObserver | undefined
let pagedRenderTask: RenderTask | null = null
let activeLoadingTask: ReturnType<typeof pdfjsLib.getDocument> | null = null
let activeLoadToken = 0
let coverCheckedFor = 0
let unmounting = false
let touchStartX = 0
let touchStartY = 0
let touchMoved = false

function snapshotPdfPrefs(): PdfPrefs {
  return {
    viewMode: viewMode.value,
    rtlMode: rtlMode.value,
    paperMode: paperMode.value,
    zoomMode: zoomMode.value,
    customScale: customScale.value,
  }
}

function flushPdfPrefs() {
  clearTimeout(prefsSaveTimer)
  if (!pendingPrefsPayload) return
  const payload = pendingPrefsPayload
  pendingPrefsPayload = null
  void preferencesStore.setPreference(PDF_DISPLAY_PREFS_KEY, payload).catch(() => {})
}

function persistPdfPrefs() {
  const payload = JSON.stringify(snapshotPdfPrefs())
  try {
    localStorage.setItem(PDF_PREFS_STORAGE_KEY, payload)
  } catch {}
  pendingPrefsPayload = payload
  clearTimeout(prefsSaveTimer)
  prefsSaveTimer = setTimeout(flushPdfPrefs, 250)
}

function applySavedServerPdfPrefs() {
  if (userModifiedPrefs) return
  const parsed = parsePdfPrefs(preferencesStore.getPreference(PDF_DISPLAY_PREFS_KEY))
  if (!parsed) return
  const next = normalizePdfPrefs(parsed, snapshotPdfPrefs())
  const viewChanged = next.viewMode !== viewMode.value
  const zoomChanged = next.zoomMode !== zoomMode.value || next.customScale !== customScale.value
  viewMode.value = next.viewMode
  rtlMode.value = next.rtlMode
  paperMode.value = next.paperMode
  zoomMode.value = next.zoomMode
  customScale.value = next.customScale
  try {
    localStorage.setItem(PDF_PREFS_STORAGE_KEY, JSON.stringify(next))
  } catch {}
  if (pdfDoc.value && (viewChanged || zoomChanged)) {
    void nextTick(() => {
      if (viewMode.value === 'paged') {
        void renderPagedPage()
      } else {
        setupScrollObserver()
        if (zoomChanged) rerenderVisibleScrollPages()
        if (viewChanged) scrollToPage(currentPage.value, 'instant')
      }
    })
  }
}

function setViewMode(mode: PdfViewMode) {
  if (viewMode.value === mode) return
  userModifiedPrefs = true
  viewMode.value = mode
  persistPdfPrefs()
  void nextTick(() => {
    if (mode === 'paged') {
      void renderPagedPage()
    } else {
      setupScrollObserver()
      scrollToPage(currentPage.value, 'instant')
    }
  })
}

function toggleRtlMode() {
  userModifiedPrefs = true
  rtlMode.value = !rtlMode.value
  persistPdfPrefs()
}

function setPaperMode(mode: PdfPaperMode) {
  if (paperMode.value === mode) return
  userModifiedPrefs = true
  paperMode.value = mode
  persistPdfPrefs()
}

watch(
  () => preferencesStore.hasLoaded,
  (loaded) => {
    if (loaded) applySavedServerPdfPrefs()
  },
)

const paperFilterStyle = computed(() => {
  if (isLight.value) {
    if (paperMode.value === 'sepia') {
      return { filter: 'sepia(0.22) contrast(0.97)' }
    }
    return undefined
  }
  if (paperMode.value === 'invert') {
    return { filter: 'invert(0.92) hue-rotate(180deg) contrast(0.96)' }
  }
  if (paperMode.value === 'sepia') {
    return { filter: 'sepia(0.32) brightness(0.86) contrast(0.95)' }
  }
  return undefined
})

const progressPercent = computed(() =>
  numPages.value > 0 ? Math.min(100, Math.round(((currentPage.value + 1) / numPages.value) * 100)) : 0,
)

const effectiveScalePercent = computed(() =>
  Math.round((zoomMode.value === 'custom' ? customScale.value : renderedScale.value) * 100),
)

function pageList() {
  return Array.from({ length: numPages.value }, (_, i) => i)
}

function wakeHud() {
  hudVisible.value = true
  clearTimeout(hudTimer)
  hudTimer = setTimeout(() => {
    if (!hudHovered.value && !showSettings.value && !showToc.value) {
      hudVisible.value = false
    }
  }, 2600)
}

function toggleHud() {
  hudVisible.value = !hudVisible.value
  if (hudVisible.value) wakeHud()
}

function commitProgress() {
  if (numPages.value <= 0) return
  const page = Math.max(0, Math.min(numPages.value - 1, currentPage.value))
  const count = numPages.value
  if (page === lastSavedPage && count === lastSavedCount) return
  lastSavedPage = page
  lastSavedCount = count
  void mangaStore.updateProgress(props.mangaId, page, { pageCount: count })
}

function syncRouteQuery() {
  if (unmounting || route.path !== '/reader' || numPages.value <= 0) return
  const page = Math.max(0, Math.min(numPages.value - 1, currentPage.value))
  const count = numPages.value
  void router.replace({
    path: '/reader',
    query: {
      ...route.query,
      manga: props.mangaId,
      page,
      total: count,
      format: 'pdf',
    },
  })
}

function scheduleSaveProgress(immediate = false) {
  if (numPages.value <= 0) return
  syncRouteQuery()

  clearTimeout(saveTimer)
  if (immediate) {
    commitProgress()
  } else {
    saveTimer = setTimeout(commitProgress, 500)
  }
}

async function resolveOutline(doc: PDFDocumentProxy) {
  try {
    const raw = await doc.getOutline()
    if (!raw?.length) {
      outline.value = []
      return
    }
    const items: OutlineEntry[] = []
    const walk = async (nodes: typeof raw, depth: number) => {
      for (const node of nodes) {
        let pageNum: number | null = null
        try {
          let dest = node.dest
          if (typeof dest === 'string') {
            dest = await doc.getDestination(dest)
          }
          if (Array.isArray(dest) && dest[0]) {
            const idx = await doc.getPageIndex(dest[0] as Parameters<PDFDocumentProxy['getPageIndex']>[0])
            pageNum = idx
          }
        } catch {
          pageNum = null
        }
        items.push({ title: node.title || 'Untitled', page: pageNum, depth: Math.min(depth, 4) })
        if (node.items?.length) {
          await walk(node.items, depth + 1)
        }
      }
    }
    await walk(raw, 0)
    outline.value = items
  } catch {
    outline.value = []
  }
}

async function maybeUploadCover(doc: PDFDocumentProxy) {
  if (coverCheckedFor === props.mangaId) return
  coverCheckedFor = props.mangaId
  try {
    const head = await fetch(getMangaCoverUrl(props.mangaId), {
      method: 'HEAD',
      credentials: 'include',
    })
    if (head.ok) return
    if (head.status !== 404) return

    const page = await doc.getPage(1)
    const baseVp = page.getViewport({ scale: 1 })
    const scale = Math.min(480 / baseVp.width, 720 / baseVp.height, 1.5)
    const vp = page.getViewport({ scale })
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(vp.width))
    canvas.height = Math.max(1, Math.round(vp.height))
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    await page.render({ canvasContext: ctx, viewport: vp, canvas }).promise
    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob((b) => resolve(b), 'image/jpeg', 0.8),
    )
    if (blob && blob.size > 0) {
      await uploadMangaCover(props.mangaId, blob)
    }
  } catch {
    // Non-fatal: typographic cover stays visible if upload fails.
  }
}

async function openPdf(useFallbackServer = false) {
  const token = ++activeLoadToken
  loading.value = true
  error.value = ''
  cleanupPdf()

  const source = useFallbackServer
    ? { url: getMangaFileUrl(props.mangaId), headers: undefined, withCredentials: true, isLocal: false }
    : resolveMediaFileSource(props.mangaId, props.fingerprint)

  try {
    const loadingTask = pdfjsLib.getDocument({
      url: source.url,
      httpHeaders: source.headers,
      withCredentials: source.withCredentials,
      disableAutoFetch: true,
      disableStream: false,
      rangeChunkSize: 256 * 1024,
    })
    activeLoadingTask = loadingTask
    const doc = await loadingTask.promise
    if (token !== activeLoadToken) {
      void loadingTask.destroy()
      return
    }
    pdfDoc.value = doc
    numPages.value = doc.numPages
    currentPage.value = Math.max(0, Math.min(doc.numPages - 1, props.initialPage || 0))

    // Probe first page aspect ratio for clean placeholders.
    try {
      const firstPage = await doc.getPage(1)
      const vp = firstPage.getViewport({ scale: 1 })
      if (vp.width > 0 && vp.height > 0) {
        defaultAspect.value = vp.height / vp.width
        pageAspects.value = { 0: defaultAspect.value }
      }
    } catch {}

    loading.value = false
    scheduleSaveProgress(true)
    void resolveOutline(doc)
    void maybeUploadCover(doc)

    await nextTick()
    updateContainerSize()
    if (viewMode.value === 'paged') {
      void renderPagedPage()
    } else {
      setupScrollObserver()
      scrollToPage(currentPage.value, 'instant')
    }
  } catch (err) {
    if (token !== activeLoadToken) return
    if (source.isLocal && !useFallbackServer) {
      await openPdf(true)
      return
    }
    error.value = err instanceof Error ? err.message : 'Unable to open PDF document.'
    loading.value = false
  }
}

function computePageScale(page: PDFPageProxy): number {
  const baseVp = page.getViewport({ scale: 1 })
  const maxW = Math.max(240, containerWidth.value - (window.innerWidth >= 768 ? 48 : 8))
  const maxH = Math.max(240, containerHeight.value - 24)
  if (zoomMode.value === 'fit-page') {
    return Math.min(maxW / baseVp.width, maxH / baseVp.height, 3)
  }
  if (zoomMode.value === 'custom') {
    return customScale.value
  }
  return Math.min(maxW / baseVp.width, 2.5)
}

async function renderPageInto(
  pageIndex: number,
  canvas: HTMLCanvasElement,
  textLayerEl: HTMLElement | undefined,
  isPaged: boolean,
) {
  const doc = pdfDoc.value
  if (!doc) return

  if (isPaged && pagedRenderTask) {
    pagedRenderTask.cancel()
    pagedRenderTask = null
  } else if (!isPaged) {
    activeRenderTasks.get(pageIndex)?.cancel()
    activeRenderTasks.delete(pageIndex)
  }

  try {
    const page = await doc.getPage(pageIndex + 1)
    const baseVp = page.getViewport({ scale: 1 })
    if (baseVp.width > 0 && baseVp.height > 0) {
      const ratio = baseVp.height / baseVp.width
      if (Math.abs((pageAspects.value[pageIndex] ?? 0) - ratio) > 0.01) {
        pageAspects.value = { ...pageAspects.value, [pageIndex]: ratio }
      }
    }

    const scale = computePageScale(page)
    renderedScale.value = scale
    const dpr = Math.min(window.devicePixelRatio || 1, 2)
    const viewport = page.getViewport({ scale })

    canvas.width = Math.max(1, Math.round(viewport.width * dpr))
    canvas.height = Math.max(1, Math.round(viewport.height * dpr))
    canvas.style.width = `${Math.round(viewport.width)}px`
    canvas.style.height = `${Math.round(viewport.height)}px`

    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, viewport.width, viewport.height)

    const task = page.render({ canvasContext: ctx, viewport, canvas })
    if (isPaged) {
      pagedRenderTask = task
    } else {
      activeRenderTasks.set(pageIndex, task)
    }
    await task.promise
    if (!isPaged) {
      renderedPages.add(pageIndex)
      activeRenderTasks.delete(pageIndex)
    }

    // Selectable text layer
    if (textLayerEl) {
      textLayerEl.innerHTML = ''
      textLayerEl.style.width = `${Math.round(viewport.width)}px`
      textLayerEl.style.height = `${Math.round(viewport.height)}px`
      textLayerEl.style.setProperty('--scale-factor', String(viewport.scale))
      try {
        const textContent = await page.getTextContent()
        const tl = new pdfjsLib.TextLayer({
          textContentSource: textContent,
          container: textLayerEl,
          viewport,
        })
        await tl.render()
      } catch {
        // Ignore cancelled text layer renders cleanly.
      }
    }
  } catch (err) {
    if (err instanceof Error && err.name === 'RenderingCancelledException') return
  }
}

async function renderPagedPage() {
  if (!pagedCanvasRef.value || !pdfDoc.value) return
  await renderPageInto(
    currentPage.value,
    pagedCanvasRef.value,
    pagedTextLayerRef.value ?? undefined,
    true,
  )
}

function setScrollPageRef(index: number, el: unknown) {
  if (el instanceof HTMLElement) {
    scrollPageEls.set(index, el)
  } else {
    scrollPageEls.delete(index)
  }
}

function setScrollCanvasRef(index: number, el: unknown) {
  if (el instanceof HTMLCanvasElement) {
    scrollCanvasEls.set(index, el)
  } else {
    scrollCanvasEls.delete(index)
  }
}

function setScrollTextRef(index: number, el: unknown) {
  if (el instanceof HTMLElement) {
    scrollTextEls.set(index, el)
  } else {
    scrollTextEls.delete(index)
  }
}

function rerenderVisibleScrollPages() {
  renderedPages.clear()
  for (const task of activeRenderTasks.values()) task.cancel()
  activeRenderTasks.clear()

  const start = Math.max(0, currentPage.value - 2)
  const end = Math.min(numPages.value - 1, currentPage.value + 2)
  for (let i = start; i <= end; i++) {
    const canvas = scrollCanvasEls.get(i)
    if (canvas) {
      void renderPageInto(i, canvas, scrollTextEls.get(i), false)
    }
  }
}

function setupScrollObserver() {
  scrollObserver?.disconnect()
  if (!scrollContainerRef.value || viewMode.value !== 'scroll') return

  const visibleRatios = new Map<number, number>()
  scrollObserver = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        const idx = Number((entry.target as HTMLElement).dataset.page)
        if (!Number.isFinite(idx)) continue
        if (entry.isIntersecting) {
          visibleRatios.set(idx, entry.intersectionRatio)
          // Prefetch nearby window around any intersecting page.
          for (let offset = -1; offset <= 2; offset++) {
            const target = idx + offset
            if (target < 0 || target >= numPages.value) continue
            if (!renderedPages.has(target) && !activeRenderTasks.has(target)) {
              const canvas = scrollCanvasEls.get(target)
              if (canvas) {
                void renderPageInto(target, canvas, scrollTextEls.get(target), false)
              }
            }
          }
        } else {
          visibleRatios.delete(idx)
          // Release far-away canvases to keep memory low on large PDFs.
          if (Math.abs(idx - currentPage.value) > 10 && renderedPages.has(idx)) {
            renderedPages.delete(idx)
            const canvas = scrollCanvasEls.get(idx)
            if (canvas) {
              canvas.width = 0
              canvas.height = 0
            }
            const textEl = scrollTextEls.get(idx)
            if (textEl) textEl.innerHTML = ''
          }
        }
      }

      if (visibleRatios.size > 0) {
        let bestIdx = currentPage.value
        let bestRatio = -1
        for (const [idx, ratio] of visibleRatios) {
          if (ratio > bestRatio) {
            bestRatio = ratio
            bestIdx = idx
          }
        }
        if (bestIdx !== currentPage.value) {
          currentPage.value = bestIdx
          scheduleSaveProgress()
        }
      }
    },
    {
      root: scrollContainerRef.value,
      rootMargin: '200px 0px',
      threshold: [0, 0.25, 0.5, 0.75, 1],
    },
  )

  for (const el of scrollPageEls.values()) {
    scrollObserver.observe(el)
  }
}

function scrollToPage(pageIndex: number, behavior: ScrollBehavior = 'smooth') {
  const el = scrollPageEls.get(pageIndex)
  if (!el || !scrollContainerRef.value) return
  el.scrollIntoView({ behavior, block: 'start' })
}

function goToPage(pageIndex: number) {
  const target = Math.max(0, Math.min(numPages.value - 1, pageIndex))
  if (target === currentPage.value && viewMode.value === 'paged') return
  currentPage.value = target
  scheduleSaveProgress()
  if (viewMode.value === 'paged') {
    void renderPagedPage()
  } else {
    scrollToPage(target, 'auto')
    const canvas = scrollCanvasEls.get(target)
    if (canvas && !renderedPages.has(target)) {
      void renderPageInto(target, canvas, scrollTextEls.get(target), false)
    }
  }
}

function stepVisual(direction: 'left' | 'right') {
  const delta = rtlMode.value
    ? direction === 'left'
      ? 1
      : -1
    : direction === 'left'
      ? -1
      : 1
  goToPage(currentPage.value + delta)
}

function adjustZoom(delta: number) {
  userModifiedPrefs = true
  const base = zoomMode.value === 'custom' ? customScale.value : renderedScale.value
  zoomMode.value = 'custom'
  customScale.value = Math.max(0.5, Math.min(3, Math.round((base + delta) * 100) / 100))
  renderedScale.value = customScale.value
  persistPdfPrefs()
  if (viewMode.value === 'paged') {
    void renderPagedPage()
  } else {
    rerenderVisibleScrollPages()
  }
}

function setZoomMode(mode: PdfZoomMode) {
  userModifiedPrefs = true
  zoomMode.value = mode
  persistPdfPrefs()
  if (viewMode.value === 'paged') {
    void renderPagedPage()
  } else {
    rerenderVisibleScrollPages()
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return
  if (event.key === 'Escape') {
    showSettings.value = false
    showToc.value = false
    return
  }
  if (event.key === 'h' || event.key === 'H') {
    toggleHud()
    return
  }
  if (viewMode.value === 'paged') {
    if (event.key === 'ArrowLeft' || event.key === 'a' || event.key === 'A') {
      event.preventDefault()
      stepVisual('left')
    } else if (event.key === 'ArrowRight' || event.key === 'd' || event.key === 'D') {
      event.preventDefault()
      stepVisual('right')
    }
  }
  if (event.key === '+' || (event.ctrlKey && event.key === '=')) {
    event.preventDefault()
    adjustZoom(0.2)
  } else if (event.key === '-' || (event.ctrlKey && event.key === '-')) {
    event.preventDefault()
    adjustZoom(-0.2)
  }
}

function handleWheel(event: WheelEvent) {
  if (event.ctrlKey || event.metaKey) {
    event.preventDefault()
    adjustZoom(event.deltaY < 0 ? 0.15 : -0.15)
    return
  }
  if (viewMode.value === 'paged' && Math.abs(event.deltaY) > Math.abs(event.deltaX)) {
    if (Math.abs(event.deltaY) < 20) return
    event.preventDefault()
    goToPage(currentPage.value + (event.deltaY > 0 ? 1 : -1))
  }
}

function handleTouchStart(event: TouchEvent) {
  if (viewMode.value !== 'paged' || event.touches.length !== 1) return
  const touch = event.touches[0]
  if (!touch) return
  touchStartX = touch.clientX
  touchStartY = touch.clientY
  touchMoved = false
}

function handleTouchMove() {
  touchMoved = true
}

function handleTouchEnd(event: TouchEvent) {
  if (viewMode.value !== 'paged' || event.changedTouches.length !== 1) return
  const touch = event.changedTouches[0]
  if (!touch) return
  const dx = touch.clientX - touchStartX
  const dy = touch.clientY - touchStartY
  if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.4) {
    stepVisual(dx > 0 ? 'left' : 'right')
    return
  }
  if (!touchMoved || (Math.abs(dx) < 10 && Math.abs(dy) < 10)) {
    const ratio = touch.clientX / Math.max(1, window.innerWidth)
    if (ratio < 0.25) stepVisual('left')
    else if (ratio > 0.75) stepVisual('right')
    else toggleHud()
  }
}

function updateContainerSize() {
  const el = containerRef.value
  if (!el) return
  const prevW = containerWidth.value
  containerWidth.value = el.clientWidth || window.innerWidth
  containerHeight.value = el.clientHeight || window.innerHeight
  if (Math.abs(containerWidth.value - prevW) > 12 && pdfDoc.value && zoomMode.value !== 'custom') {
    if (viewMode.value === 'paged') {
      void renderPagedPage()
    } else {
      rerenderVisibleScrollPages()
    }
  }
}

function cleanupPdf() {
  scrollObserver?.disconnect()
  pagedRenderTask?.cancel()
  pagedRenderTask = null
  for (const task of activeRenderTasks.values()) task.cancel()
  activeRenderTasks.clear()
  renderedPages.clear()
  if (activeLoadingTask) {
    void activeLoadingTask.destroy()
    activeLoadingTask = null
  }
  pdfDoc.value = null
}

function placeholderStyle(index: number) {
  const ratio = pageAspects.value[index] ?? defaultAspect.value
  const w = Math.min(Math.max(240, containerWidth.value - (window.innerWidth >= 768 ? 48 : 8)), 1000)
  const scaledW = zoomMode.value === 'custom' ? Math.round(w * (customScale.value / 1)) : w
  return {
    minHeight: `${Math.round(Math.min(scaledW, containerWidth.value) * ratio)}px`,
  }
}

function handleScrubberInput(event: Event) {
  const val = Number((event.target as HTMLInputElement).value)
  if (Number.isFinite(val)) goToPage(val)
}

onMounted(() => {
  if (!preferencesStore.hasLoaded) {
    void preferencesStore.loadPreferences()
  }
  updateContainerSize()
  resizeObserver = new ResizeObserver(updateContainerSize)
  if (containerRef.value) resizeObserver.observe(containerRef.value)
  window.addEventListener('keydown', handleKeydown)
  wakeHud()
  void openPdf()
})

onBeforeUnmount(() => {
  unmounting = true
  clearTimeout(hudTimer)
  clearTimeout(saveTimer)
  flushPdfPrefs()
  commitProgress()
  resizeObserver?.disconnect()
  window.removeEventListener('keydown', handleKeydown)
  cleanupPdf()
})

watch(
  () => props.mangaId,
  () => {
    coverCheckedFor = 0
    lastSavedPage = -1
    lastSavedCount = 0
    void openPdf()
  },
)
</script>

<template>
  <div
    ref="containerRef"
    class="relative flex h-dvh w-full flex-col overflow-hidden bg-canvas select-text"
    @mousemove="wakeHud"
    @wheel="handleWheel"
  >
    <!-- Loading -->
    <div
      v-if="loading"
      role="status"
      class="flex flex-1 flex-col items-center justify-center gap-3 font-mono text-xs uppercase tracking-wider text-fg-muted"
    >
      <Loader2 class="h-5 w-5 animate-spin text-accent" aria-hidden="true" />
      <span>Opening PDF…</span>
    </div>

    <!-- Error -->
    <div v-else-if="error" class="dot-canvas flex flex-1 items-center justify-center p-6">
      <div class="press-frame w-full max-w-md space-y-4 p-6">
        <p class="section-stamp text-danger">PDF // Load Failed</p>
        <p class="text-sm text-fg-muted">{{ error }}</p>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-primary" @click="openPdf(false)">
            <RefreshCw class="h-3.5 w-3.5" aria-hidden="true" />
            <span>Retry</span>
          </button>
          <RouterLink :to="props.backTo" class="btn-secondary">
            <ArrowLeft class="h-3.5 w-3.5" aria-hidden="true" />
            <span>Library</span>
          </RouterLink>
        </div>
      </div>
    </div>

    <!-- PDF Content -->
    <template v-else>
      <!-- Continuous Scroll Mode -->
      <div
        v-if="viewMode === 'scroll'"
        ref="scrollContainerRef"
        class="flex-1 overflow-auto bg-canvas px-1 py-4 md:px-6 md:py-6"
        @click.self="toggleHud"
      >
        <div class="mx-auto flex flex-col items-center gap-4 pb-20">
          <div
            v-for="pageIdx in pageList()"
            :key="pageIdx"
            :ref="(el) => setScrollPageRef(pageIdx, el)"
            :data-page="pageIdx"
            class="relative flex items-center justify-center border border-line bg-white shadow-sm"
            :style="[placeholderStyle(pageIdx), paperFilterStyle]"
          >
            <canvas
              :ref="(el) => setScrollCanvasRef(pageIdx, el)"
              class="block max-w-full"
            />
            <div
              :ref="(el) => setScrollTextRef(pageIdx, el)"
              class="pdf-text-layer"
            />
            <span
              class="pointer-events-none absolute right-2 top-2 rounded-[1px] bg-black/55 px-1.5 py-0.5 font-mono text-[9px] font-bold text-white opacity-0 transition-opacity hover:opacity-100"
            >
              {{ pageIdx + 1 }}
            </span>
          </div>
        </div>
      </div>

      <!-- Single Page Mode -->
      <div
        v-else
        class="flex flex-1 items-center justify-center overflow-auto bg-canvas p-2 md:p-6"
        @touchstart="handleTouchStart"
        @touchmove="handleTouchMove"
        @touchend="handleTouchEnd"
        @click.self="toggleHud"
      >
        <div class="relative border border-line bg-white shadow-md" :style="paperFilterStyle">
          <canvas ref="pagedCanvasRef" class="block max-w-full" />
          <div ref="pagedTextLayerRef" class="pdf-text-layer" />
        </div>
      </div>
    </template>

    <!-- Auto-hiding Top HUD -->
    <header
      class="pointer-events-none fixed inset-x-0 top-0 z-40 flex items-center justify-between gap-2 p-3 transition-opacity duration-200"
      :class="hudVisible ? 'opacity-100' : 'opacity-0'"
      @mouseenter="hudHovered = true"
      @mouseleave="
        () => {
          hudHovered = false
          wakeHud()
        }
      "
    >
      <div
        class="flex min-w-0 items-center gap-2 rounded-[2px] border border-line-strong bg-surface/95 px-2 py-1.5 shadow-[3px_3px_0_rgba(0,0,0,0.45)] backdrop-blur-sm"
        :class="hudVisible ? 'pointer-events-auto' : 'pointer-events-none'"
      >
        <RouterLink :to="props.backTo" class="btn-icon h-8 w-8 shrink-0" aria-label="Back to library" title="Back to library">
          <ArrowLeft class="h-4 w-4" :stroke-width="2" />
        </RouterLink>
        <FormatStamp format="pdf" />
        <span class="max-w-[160px] truncate font-display text-xs font-bold uppercase tracking-tight text-fg sm:max-w-[280px]">
          {{ title || fileName }}
        </span>
      </div>

      <div
        class="relative flex items-center gap-1 rounded-[2px] border border-line-strong bg-surface/95 px-1.5 py-1.5 shadow-[3px_3px_0_rgba(0,0,0,0.45)] backdrop-blur-sm"
        :class="hudVisible ? 'pointer-events-auto' : 'pointer-events-none'"
      >
        <DeviceUploadButton
          v-if="canUploadToServer"
          variant="icon"
          :manga-id="mangaId"
          :fingerprint="fingerprint"
          :title="title || fileName"
          @error="uploadError = $event"
        />

        <button
          v-if="outline.length"
          type="button"
          class="btn-icon h-7 w-7"
          :class="showToc ? 'bg-elevated text-accent' : ''"
          aria-label="Table of contents"
          title="Outline"
          @click="
            () => {
              showToc = !showToc
              showSettings = false
            }
          "
        >
          <List class="h-4 w-4" :stroke-width="2" />
        </button>

        <button
          type="button"
          class="btn-icon h-7 w-7"
          :class="showSettings ? 'bg-elevated text-accent' : ''"
          aria-label="PDF display settings"
          title="Display settings"
          @click="
            () => {
              showSettings = !showSettings
              showToc = false
            }
          "
        >
          <SlidersHorizontal class="h-4 w-4" :stroke-width="2" />
        </button>

        <button
          type="button"
          class="btn-icon h-7 w-7"
          :aria-label="isLight ? 'Switch to dark theme' : 'Switch to light theme'"
          title="Toggle theme"
          @click="toggleTheme"
        >
          <Sun v-if="isLight" class="h-4 w-4" :stroke-width="2" />
          <Moon v-else class="h-4 w-4" :stroke-width="2" />
        </button>

        <!-- Display Settings Popover -->
        <div
          v-if="showSettings"
          class="absolute right-0 top-full mt-2 w-64 space-y-3 rounded-[2px] border border-line-strong bg-surface p-3.5 shadow-[4px_4px_0_var(--press-shadow)]"
        >
          <div class="space-y-1.5">
            <p class="section-stamp text-[9px]">Mode</p>
            <div class="grid grid-cols-2 gap-1.5">
              <button
                type="button"
                class="rounded-[2px] border px-2 py-1.5 font-mono text-[10px] font-bold uppercase"
                :class="
                  viewMode === 'scroll'
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-elevated text-fg-muted hover:text-fg'
                "
                @click="setViewMode('scroll')"
              >
                Scroll
              </button>
              <button
                type="button"
                class="rounded-[2px] border px-2 py-1.5 font-mono text-[10px] font-bold uppercase"
                :class="
                  viewMode === 'paged'
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-elevated text-fg-muted hover:text-fg'
                "
                @click="setViewMode('paged')"
              >
                Paged
              </button>
            </div>
          </div>

          <div v-if="viewMode === 'paged'" class="flex items-center justify-between">
            <span class="font-mono text-[10px] font-bold uppercase text-fg-muted">RTL Direction</span>
            <button
              type="button"
              class="hw-switch"
              :data-on="rtlMode"
              :aria-checked="rtlMode"
              role="switch"
              @click="toggleRtlMode"
            >
              <span class="hw-switch-thumb" />
            </button>
          </div>

          <div class="space-y-1.5">
            <p class="section-stamp text-[9px]">Paper Tint</p>
            <div class="grid grid-cols-3 gap-1">
              <button
                v-for="mode in (['original', 'invert', 'sepia'] as const)"
                :key="mode"
                type="button"
                class="rounded-[2px] border px-1.5 py-1.5 font-mono text-[9px] font-bold uppercase"
                :class="
                  paperMode === mode
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line bg-elevated text-fg-muted hover:text-fg'
                "
                @click="setPaperMode(mode)"
              >
                {{ mode }}
              </button>
            </div>
          </div>

          <div class="space-y-1.5">
            <div class="flex items-center justify-between">
              <p class="section-stamp text-[9px]">Zoom</p>
              <span class="font-mono text-[10px] font-bold text-fg tabular-nums">
                {{ effectiveScalePercent }}%
              </span>
            </div>
            <div class="flex items-center gap-1">
              <button type="button" class="btn-secondary h-7 flex-1 px-2 text-[10px]" @click="adjustZoom(-0.2)">
                <Minus class="h-3 w-3" />
              </button>
              <button
                type="button"
                class="btn-secondary h-7 flex-1 px-2 text-[10px]"
                :class="zoomMode === 'fit-width' ? 'border-accent text-accent' : ''"
                @click="setZoomMode('fit-width')"
              >
                Width
              </button>
              <button
                type="button"
                class="btn-secondary h-7 flex-1 px-2 text-[10px]"
                :class="zoomMode === 'fit-page' ? 'border-accent text-accent' : ''"
                @click="setZoomMode('fit-page')"
              >
                <Maximize2 class="h-3 w-3" />
              </button>
              <button type="button" class="btn-secondary h-7 flex-1 px-2 text-[10px]" @click="adjustZoom(0.2)">
                <Plus class="h-3 w-3" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </header>

    <!-- Outline Drawer -->
    <aside
      v-if="showToc && outline.length"
      class="fixed inset-y-0 left-0 z-50 flex w-72 max-w-[85vw] flex-col border-r-2 border-line-strong bg-surface shadow-[6px_0_24px_rgba(0,0,0,0.45)]"
      aria-label="PDF Outline"
    >
      <div class="flex items-center justify-between border-b border-line-strong px-4 py-3">
        <span class="section-stamp text-fg">Outline</span>
        <button type="button" class="btn-icon h-7 w-7" aria-label="Close outline" @click="showToc = false">
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="flex-1 overflow-y-auto p-2">
        <button
          v-for="(item, idx) in outline"
          :key="idx"
          type="button"
          class="flex w-full items-baseline justify-between gap-2 rounded-[2px] px-2.5 py-2 text-left text-xs transition-colors hover:bg-elevated"
          :class="
            item.page !== null && item.page === currentPage
              ? 'bg-accent-soft font-semibold text-accent'
              : 'text-fg'
          "
          :style="{ paddingLeft: `${10 + item.depth * 14}px` }"
          :disabled="item.page === null"
          @click="
            () => {
              if (item.page !== null) {
                goToPage(item.page)
                showToc = false
              }
            }
          "
        >
          <span class="truncate">{{ item.title }}</span>
          <span v-if="item.page !== null" class="shrink-0 font-mono text-[10px] text-fg-subtle tabular-nums">
            {{ item.page + 1 }}
          </span>
        </button>
      </div>
    </aside>

    <!-- Bottom HUD Bar -->
    <footer
      v-if="!loading && !error && numPages > 0"
      class="pointer-events-none fixed inset-x-0 bottom-0 z-40 flex justify-center p-3 transition-opacity duration-200"
      :class="hudVisible ? 'opacity-100' : 'opacity-0'"
      @mouseenter="hudHovered = true"
      @mouseleave="
        () => {
          hudHovered = false
          wakeHud()
        }
      "
    >
      <div
        class="flex w-full max-w-xl items-center gap-2.5 rounded-[2px] border border-line-strong bg-surface/95 px-2.5 py-1 shadow-[3px_3px_0_rgba(0,0,0,0.45)] backdrop-blur-sm"
        :class="hudVisible ? 'pointer-events-auto' : 'pointer-events-none'"
      >
        <button
          type="button"
          class="btn-icon h-9 w-9 shrink-0"
          :disabled="currentPage <= 0"
          aria-label="Previous page"
          @click="goToPage(currentPage - 1)"
        >
          <ChevronLeft class="h-4 w-4" />
        </button>

        <input
          type="range"
          min="0"
          :max="Math.max(0, numPages - 1)"
          :value="currentPage"
          aria-label="Jump to page"
          class="reader-scrubber flex-1"
          :style="{ '--scrub-pct': `${progressPercent}%` }"
          @input="handleScrubberInput"
        />

        <span class="shrink-0 font-mono text-[11px] font-bold text-fg tabular-nums">
          P.{{ currentPage + 1 }} / {{ numPages }}
        </span>

        <span class="hidden shrink-0 font-mono text-[10px] font-bold text-accent tabular-nums sm:inline">
          {{ progressPercent }}%
        </span>

        <span
          v-if="isLocal || deviceName"
          class="hidden max-w-[100px] truncate rounded-[1px] border border-line bg-elevated px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-fg-muted sm:inline"
        >
          {{ isLocal ? 'LOCAL' : deviceName }}
        </span>

        <button
          type="button"
          class="btn-icon h-9 w-9 shrink-0"
          :disabled="currentPage >= numPages - 1"
          aria-label="Next page"
          @click="goToPage(currentPage + 1)"
        >
          <ChevronRight class="h-4 w-4" />
        </button>
      </div>
    </footer>

    <div
      v-if="uploadError"
      role="alert"
      class="fixed bottom-16 left-1/2 z-50 -translate-x-1/2 rounded-[2px] border border-danger bg-surface px-3 py-2 font-mono text-xs text-danger shadow-md"
    >
      {{ uploadError }}
    </div>
  </div>
</template>

<style scoped>
.pdf-text-layer {
  position: absolute;
  inset: 0;
  overflow: hidden;
  line-height: 1;
  opacity: 0.25;
  text-align: initial;
  user-select: text;
  pointer-events: auto;
}

.pdf-text-layer :deep(span),
.pdf-text-layer :deep(br) {
  color: transparent;
  position: absolute;
  white-space: pre;
  cursor: text;
  transform-origin: 0% 0%;
}

.pdf-text-layer :deep(::selection) {
  background: color-mix(in srgb, var(--accent) 45%, transparent);
}
</style>
