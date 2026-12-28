<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  List,
  Loader2,
  Minus,
  Moon,
  Plus,
  RefreshCw,
  SlidersHorizontal,
  Sun,
  X,
} from 'lucide-vue-next'
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import ePub, { type Book, type NavItem, type Rendition } from 'epubjs'
import { resolveMediaFileSource } from '../../api/localBridge'
import { getMangaFileUrl } from '../../api/manga'
import { useMangaStore } from '../../stores/manga'
import { EPUB_DISPLAY_PREFS_KEY, usePreferencesStore } from '../../stores/preferences'
import { useTheme } from '../../composables/useTheme'
import FormatStamp from '../ui/FormatStamp.vue'
import DeviceUploadButton from '../ui/DeviceUploadButton.vue'

type EpubFontPreset = 'serif' | 'sans' | 'publisher'
type EpubFlowMode = 'paginated' | 'scrolled'
type EpubWidthMode = 'narrow' | 'standard' | 'wide'

interface FlatTocItem {
  id: string
  label: string
  href: string
  depth: number
}

interface EpubPrefs {
  fontPreset: EpubFontPreset
  flow: EpubFlowMode
  fontSize: number
  lineHeight: number
  width: EpubWidthMode
}

interface RelocatedPayload {
  start?: {
    cfi?: string
    href?: string
    percentage?: number
  }
}

const PREFS_KEY = 'ohara:epub-prefs'
const GOOGLE_FONTS_HREF =
  'https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=JetBrains+Mono:wght@400;500;600;700&family=Newsreader:ital,opsz,wght@0,6..72,400..600;1,6..72,400..600&family=Space+Grotesk:wght@500;600;700&display=swap'

const props = defineProps<{
  mangaId: number
  title: string
  fileName: string
  fingerprint: string
  initialPage: number
  initialLocation: string
  deviceName: string
  isLocal: boolean
  canUploadToServer: boolean
  backTo: RouteLocationRaw
}>()

const route = useRoute()
const router = useRouter()
const mangaStore = useMangaStore()
const preferencesStore = usePreferencesStore()
const { isLight, toggleTheme } = useTheme()

function parseEpubPrefs(raw: string | null | undefined): Partial<EpubPrefs> | null {
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as Partial<EpubPrefs>
    return parsed && typeof parsed === 'object' ? parsed : null
  } catch {
    return null
  }
}

function normalizeEpubPrefs(parsed: Partial<EpubPrefs> | null, base: EpubPrefs): EpubPrefs {
  if (!parsed) return base
  return {
    fontPreset:
      parsed.fontPreset === 'serif' || parsed.fontPreset === 'sans' || parsed.fontPreset === 'publisher'
        ? parsed.fontPreset
        : base.fontPreset,
    flow: parsed.flow === 'paginated' || parsed.flow === 'scrolled' ? parsed.flow : base.flow,
    fontSize:
      typeof parsed.fontSize === 'number' && Number.isFinite(parsed.fontSize)
        ? Math.max(80, Math.min(160, parsed.fontSize))
        : base.fontSize,
    lineHeight:
      typeof parsed.lineHeight === 'number' && Number.isFinite(parsed.lineHeight)
        ? Math.max(1.4, Math.min(2.0, parsed.lineHeight))
        : base.lineHeight,
    width:
      parsed.width === 'narrow' || parsed.width === 'standard' || parsed.width === 'wide'
        ? parsed.width
        : base.width,
  }
}

function loadPrefs(): EpubPrefs {
  const defaults: EpubPrefs = {
    fontPreset: 'serif',
    flow: 'paginated',
    fontSize: 110,
    lineHeight: 1.65,
    width: 'standard',
  }
  const fromServer = parseEpubPrefs(preferencesStore.getPreference(EPUB_DISPLAY_PREFS_KEY))
  if (fromServer) return normalizeEpubPrefs(fromServer, defaults)
  try {
    const fromLocal = parseEpubPrefs(localStorage.getItem(PREFS_KEY))
    if (fromLocal) return normalizeEpubPrefs(fromLocal, defaults)
  } catch {}
  return defaults
}

const prefs = ref<EpubPrefs>(loadPrefs())
const bookRef = shallowRef<Book | null>(null)
const renditionRef = shallowRef<Rendition | null>(null)
const viewerEl = ref<HTMLElement | null>(null)

const loading = ref(true)
const error = ref('')
const isFixedLayout = ref(false)
const toc = ref<FlatTocItem[]>([])
const currentHref = ref('')
const currentCfi = ref(props.initialLocation || '')
const currentPercent = ref(Math.max(0, Math.min(100, props.initialPage || 0)))
const locationsReady = ref(false)
const currentChapterLabel = ref('')

const hudVisible = ref(true)
const hudHovered = ref(false)
const showSettings = ref(false)
const showToc = ref(false)
const uploadError = ref('')

let hudTimer: ReturnType<typeof setTimeout> | undefined
let saveTimer: ReturnType<typeof setTimeout> | undefined
let prefsSaveTimer: ReturnType<typeof setTimeout> | undefined
let pendingPrefsPayload: string | null = null
let userModifiedPrefs = false
let lastSavedKey = ''
let activeLoadToken = 0
let unmounting = false
let touchStartX = 0
let touchStartY = 0
let touchStartTime = 0

function flushPrefs() {
  clearTimeout(prefsSaveTimer)
  if (!pendingPrefsPayload) return
  const payload = pendingPrefsPayload
  pendingPrefsPayload = null
  void preferencesStore.setPreference(EPUB_DISPLAY_PREFS_KEY, payload).catch(() => {})
}

function persistPrefs() {
  const payload = JSON.stringify(prefs.value)
  try {
    localStorage.setItem(PREFS_KEY, payload)
  } catch {}
  pendingPrefsPayload = payload
  clearTimeout(prefsSaveTimer)
  prefsSaveTimer = setTimeout(flushPrefs, 250)
}

function applySavedServerEpubPrefs() {
  if (userModifiedPrefs) return
  const parsed = parseEpubPrefs(preferencesStore.getPreference(EPUB_DISPLAY_PREFS_KEY))
  if (!parsed) return
  const next = normalizeEpubPrefs(parsed, prefs.value)
  const flowChanged = next.flow !== prefs.value.flow
  prefs.value = next
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify(next))
  } catch {}
  if (bookRef.value) {
    if (flowChanged && !isFixedLayout.value) {
      void mountRendition(bookRef.value, currentCfi.value || undefined)
    } else {
      applyRenditionTheme()
    }
  }
}

watch(
  () => preferencesStore.hasLoaded,
  (loaded) => {
    if (loaded) applySavedServerEpubPrefs()
  },
)

const maxWidthStyle = computed(() => {
  if (isFixedLayout.value) return undefined
  switch (prefs.value.width) {
    case 'narrow':
      return { maxWidth: '38rem' }
    case 'wide':
      return { maxWidth: '58rem' }
    default:
      return { maxWidth: '46rem' }
  }
})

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

function buildThemeCss(): Record<string, Record<string, string>> {
  if (isFixedLayout.value) return {}

  const dark = !isLight.value
  const bg = dark ? '#080808' : '#eceae3'
  const fg = dark ? '#f3f3f0' : '#141416'
  const fgMuted = dark ? '#a1a1a1' : '#53535b'
  const border = dark ? '#2f2f2f' : '#c7c3b7'
  const accent = dark ? '#ff5500' : '#e04600'
  const selectionBg = dark ? 'rgba(255, 85, 0, 0.28)' : 'rgba(224, 70, 0, 0.22)'
  const codeBg = dark ? '#141414' : '#e4e1d8'

  const base: Record<string, Record<string, string>> = {
    'html, body': {
      'background-color': `${bg} !important`,
      color: `${fg} !important`,
      margin: '0 !important',
    },
    'a, a:link, a:visited': {
      color: `${accent} !important`,
      'text-decoration-color': `${accent} !important`,
    },
    '::selection': {
      background: `${selectionBg} !important`,
    },
    'img, svg, image': {
      'max-width': '100% !important',
    },
  }

  if (prefs.value.fontPreset === 'publisher') {
    return base
  }

  const bodyFont =
    prefs.value.fontPreset === 'serif'
      ? "'Newsreader', Georgia, Cambria, 'Times New Roman', serif"
      : "'Inter', ui-sans-serif, system-ui, -apple-system, sans-serif"

  return {
    ...base,
    body: {
      'background-color': `${bg} !important`,
      color: `${fg} !important`,
      'font-family': `${bodyFont} !important`,
      'line-height': `${prefs.value.lineHeight} !important`,
      'font-feature-settings': "'kern' 1, 'liga' 1",
    },
    'p, li, dd, dt, blockquote': {
      'font-family': `${bodyFont} !important`,
      'line-height': `${prefs.value.lineHeight} !important`,
      color: `${fg} !important`,
    },
    'h1, h2, h3, h4': {
      'font-family': "'Space Grotesk', ui-sans-serif, system-ui, sans-serif !important",
      color: `${fg} !important`,
      'letter-spacing': '-0.02em !important',
      'line-height': '1.2 !important',
    },
    'code, pre, kbd, samp': {
      'font-family': "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace !important",
      'background-color': `${codeBg} !important`,
      color: `${fg} !important`,
    },
    'figcaption, aside, .footnote, .caption': {
      'font-family': "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace !important",
      color: `${fgMuted} !important`,
    },
    blockquote: {
      'border-left': `3px solid ${accent} !important`,
      'padding-left': '1em !important',
      color: `${fgMuted} !important`,
    },
    hr: {
      border: 'none !important',
      'border-top': `1px solid ${border} !important`,
    },
  }
}

function applyRenditionTheme() {
  const rendition = renditionRef.value
  if (!rendition || isFixedLayout.value) return
  rendition.themes.register('ohara-press', buildThemeCss())
  rendition.themes.select('ohara-press')
  if (prefs.value.fontPreset === 'publisher') {
    rendition.themes.fontSize(`${prefs.value.fontSize}%`)
  } else {
    rendition.themes.fontSize(`${prefs.value.fontSize}%`)
  }
}

function injectFontsIntoContent(contents: { document?: Document }) {
  const doc = contents.document
  if (!doc || !doc.head) return
  if (!doc.head.querySelector('link[data-ohara-fonts="1"]')) {
    const link = doc.createElement('link')
    link.rel = 'stylesheet'
    link.href = GOOGLE_FONTS_HREF
    link.dataset.oharaFonts = '1'
    doc.head.appendChild(link)
  }
}

function flattenToc(items: NavItem[], depth = 0): FlatTocItem[] {
  const out: FlatTocItem[] = []
  for (const item of items) {
    out.push({
      id: item.id || `${depth}-${item.href}-${out.length}`,
      label: (item.label || 'Untitled').trim(),
      href: item.href,
      depth: Math.min(depth, 4),
    })
    if (item.subitems?.length) {
      out.push(...flattenToc(item.subitems, depth + 1))
    }
  }
  return out
}

function matchChapterLabel(href: string) {
  if (!href || !toc.value.length) return
  const normalized = href.split('#')[0] ?? href
  const match = toc.value.find((item) => {
    const itemBase = item.href.split('#')[0] ?? item.href
    return normalized.endsWith(itemBase) || itemBase.endsWith(normalized)
  })
  if (match) currentChapterLabel.value = match.label
}

function commitProgress() {
  const percent = Math.max(0, Math.min(100, Math.round(currentPercent.value)))
  const location = currentCfi.value
  const key = `${percent}:${location}`
  if (key === lastSavedKey) return
  lastSavedKey = key
  void mangaStore.updateProgress(props.mangaId, percent, location ? { location } : undefined)
}

function syncRouteQuery() {
  if (unmounting || route.path !== '/reader') return
  const percent = Math.max(0, Math.min(100, Math.round(currentPercent.value)))
  void router.replace({
    path: '/reader',
    query: {
      ...route.query,
      manga: props.mangaId,
      page: percent,
      total: 100,
      format: 'epub',
    },
  })
}

function scheduleSaveProgress(immediate = false) {
  syncRouteQuery()

  clearTimeout(saveTimer)
  if (immediate) {
    commitProgress()
  } else {
    saveTimer = setTimeout(commitProgress, 500)
  }
}

async function fetchEpubBuffer(useFallbackServer = false): Promise<{
  buffer: ArrayBuffer
  isLocal: boolean
}> {
  const source = useFallbackServer
    ? { url: getMangaFileUrl(props.mangaId), headers: undefined, withCredentials: true, isLocal: false }
    : resolveMediaFileSource(props.mangaId, props.fingerprint)

  try {
    const res = await fetch(source.url, {
      credentials: source.withCredentials ? 'include' : 'omit',
      headers: source.headers,
    })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const buffer = await res.arrayBuffer()
    return { buffer, isLocal: source.isLocal }
  } catch (err) {
    if (source.isLocal && !useFallbackServer) {
      return fetchEpubBuffer(true)
    }
    throw err
  }
}

async function mountRendition(book: Book, targetCfi?: string) {
  const el = viewerEl.value
  if (!el) return

  if (renditionRef.value) {
    renditionRef.value.destroy()
    renditionRef.value = null
  }
  el.innerHTML = ''

  const flow: EpubFlowMode = isFixedLayout.value ? 'paginated' : prefs.value.flow
  const rendition = book.renderTo(el, {
    width: '100%',
    height: '100%',
    flow: flow === 'scrolled' ? 'scrolled-doc' : 'paginated',
    spread: isFixedLayout.value ? 'auto' : 'none',
    allowScriptedContent: false,
  })
  renditionRef.value = rendition

  rendition.hooks.content.register((contents: { document?: Document }) => {
    if (!isFixedLayout.value) {
      injectFontsIntoContent(contents)
    }
    const doc = contents.document
    if (!doc) return
    doc.addEventListener('keydown', handleKeydown)
    doc.addEventListener('mousemove', wakeHud)
    doc.addEventListener('touchstart', (e) => handleTouchStart(e), { passive: true })
    doc.addEventListener('touchend', (e) => handleTouchEnd(e), { passive: true })
    doc.addEventListener('click', (e) => {
      const target = e.target as HTMLElement | null
      if (target?.closest('a, button, input, select, textarea')) return
      const win = doc.defaultView
      if (win?.getSelection()?.toString().trim()) return
      const w = win?.innerWidth || 1
      const x = e.clientX / w
      if (flow === 'paginated') {
        if (x < 0.22) void prevPage()
        else if (x > 0.78) void nextPage()
        else toggleHud()
      } else {
        toggleHud()
      }
    })
  })

  applyRenditionTheme()

  rendition.on('relocated', (loc: RelocatedPayload) => {
    const cfi = loc.start?.cfi
    const href = loc.start?.href
    if (cfi) currentCfi.value = cfi
    if (href) {
      currentHref.value = href
      matchChapterLabel(href)
    }
    if (locationsReady.value && cfi && book.locations.length() > 0) {
      const pct = book.locations.percentageFromCfi(cfi)
      if (Number.isFinite(pct)) {
        currentPercent.value = Math.max(0, Math.min(100, Math.round(pct * 100)))
      }
    } else if (typeof loc.start?.percentage === 'number' && Number.isFinite(loc.start.percentage)) {
      currentPercent.value = Math.max(0, Math.min(100, Math.round(loc.start.percentage * 100)))
    }
    scheduleSaveProgress()
  })

  try {
    if (targetCfi) {
      await rendition.display(targetCfi)
    } else {
      await rendition.display()
    }
  } catch {
    await rendition.display()
  }
}

async function openEpub(useFallbackServer = false) {
  const token = ++activeLoadToken
  loading.value = true
  error.value = ''
  cleanupEpub()

  try {
    const { buffer } = await fetchEpubBuffer(useFallbackServer)
    if (token !== activeLoadToken) return

    const book = ePub(buffer)
    bookRef.value = book
    await book.ready
    if (token !== activeLoadToken) {
      book.destroy()
      return
    }

    const pkg = book.packaging as { metadata?: { layout?: string } } | undefined
    isFixedLayout.value = pkg?.metadata?.layout?.toLowerCase() === 'pre-paginated'

    const nav = await book.loaded.navigation
    toc.value = flattenToc(nav?.toc ?? [])
    loading.value = false

    await mountRendition(book, props.initialLocation || currentCfi.value || undefined)

    // Generate CFI locations asynchronously for accurate percentage scrubber.
    void book.locations
      .generate(1600)
      .then(() => {
        if (token !== activeLoadToken) return
        locationsReady.value = true
        if (!props.initialLocation && props.initialPage > 0 && book.locations.length() > 0) {
          const targetCfi = book.locations.cfiFromPercentage(Math.min(0.99, props.initialPage / 100))
          if (targetCfi) void renditionRef.value?.display(targetCfi)
        } else if (currentCfi.value && book.locations.length() > 0) {
          const pct = book.locations.percentageFromCfi(currentCfi.value)
          if (Number.isFinite(pct)) currentPercent.value = Math.round(pct * 100)
        }
      })
      .catch(() => {})
  } catch (err) {
    if (token !== activeLoadToken) return
    error.value = err instanceof Error ? err.message : 'Unable to open EPUB book.'
    loading.value = false
  }
}

async function prevPage() {
  if (!renditionRef.value) return
  await renditionRef.value.prev()
}

async function nextPage() {
  if (!renditionRef.value) return
  await renditionRef.value.next()
}

async function jumpToToc(href: string) {
  showToc.value = false
  if (!renditionRef.value) return
  await renditionRef.value.display(href)
}

function handleScrubberInput(event: Event) {
  const pct = Number((event.target as HTMLInputElement).value)
  if (Number.isFinite(pct)) currentPercent.value = pct
}

function handleScrubberChange(event: Event) {
  const pct = Number((event.target as HTMLInputElement).value)
  if (!Number.isFinite(pct) || !bookRef.value || !renditionRef.value) return
  currentPercent.value = pct
  if (locationsReady.value && bookRef.value.locations.length() > 0) {
    const cfi = bookRef.value.locations.cfiFromPercentage(Math.max(0, Math.min(0.999, pct / 100)))
    if (cfi) void renditionRef.value.display(cfi)
  }
}

function setFontPreset(preset: EpubFontPreset) {
  userModifiedPrefs = true
  prefs.value.fontPreset = preset
  persistPrefs()
  applyRenditionTheme()
}

function setFlowMode(flow: EpubFlowMode) {
  if (prefs.value.flow === flow) return
  userModifiedPrefs = true
  prefs.value.flow = flow
  persistPrefs()
  if (bookRef.value) {
    void mountRendition(bookRef.value, currentCfi.value || undefined)
  }
}

function setWidthMode(width: EpubWidthMode) {
  userModifiedPrefs = true
  prefs.value.width = width
  persistPrefs()
  setTimeout(() => {
    const el = viewerEl.value
    if (el) renditionRef.value?.resize(el.clientWidth, el.clientHeight)
  }, 50)
}

function adjustFontSize(delta: number) {
  userModifiedPrefs = true
  prefs.value.fontSize = Math.max(80, Math.min(160, prefs.value.fontSize + delta))
  persistPrefs()
  applyRenditionTheme()
}

function adjustLineHeight(delta: number) {
  userModifiedPrefs = true
  prefs.value.lineHeight = Math.max(
    1.4,
    Math.min(2.0, Math.round((prefs.value.lineHeight + delta) * 100) / 100),
  )
  persistPrefs()
  applyRenditionTheme()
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
  if (isFixedLayout.value || prefs.value.flow === 'paginated') {
    if (event.key === 'ArrowLeft' || event.key === 'a' || event.key === 'A') {
      event.preventDefault()
      void prevPage()
    } else if (event.key === 'ArrowRight' || event.key === 'd' || event.key === 'D') {
      event.preventDefault()
      void nextPage()
    }
  }
}

function handleTouchStart(event: TouchEvent) {
  if (event.touches.length !== 1) return
  const touch = event.touches[0]
  if (!touch) return
  touchStartX = touch.clientX
  touchStartY = touch.clientY
  touchStartTime = Date.now()
}

function handleTouchEnd(event: TouchEvent) {
  if ((!isFixedLayout.value && prefs.value.flow !== 'paginated') || event.changedTouches.length !== 1) {
    return
  }
  const touch = event.changedTouches[0]
  if (!touch) return
  const dx = touch.clientX - touchStartX
  const dy = touch.clientY - touchStartY
  const elapsed = Date.now() - touchStartTime
  if (elapsed < 600 && Math.abs(dx) > 48 && Math.abs(dx) > Math.abs(dy) * 1.4) {
    if (dx > 0) void prevPage()
    else void nextPage()
  }
}

function cleanupEpub() {
  if (renditionRef.value) {
    renditionRef.value.destroy()
    renditionRef.value = null
  }
  if (bookRef.value) {
    bookRef.value.destroy()
    bookRef.value = null
  }
  locationsReady.value = false
}

watch(isLight, () => {
  applyRenditionTheme()
})

watch(
  () => props.mangaId,
  () => {
    lastSavedKey = ''
    currentCfi.value = props.initialLocation || ''
    currentPercent.value = Math.max(0, Math.min(100, props.initialPage || 0))
    void openEpub()
  },
)

onMounted(() => {
  if (!preferencesStore.hasLoaded) {
    void preferencesStore.loadPreferences()
  }
  window.addEventListener('keydown', handleKeydown)
  wakeHud()
  void openEpub()
})

onBeforeUnmount(() => {
  unmounting = true
  clearTimeout(hudTimer)
  clearTimeout(saveTimer)
  flushPrefs()
  commitProgress()
  window.removeEventListener('keydown', handleKeydown)
  cleanupEpub()
})
</script>

<template>
  <div
    class="relative flex h-dvh w-full flex-col overflow-hidden bg-canvas"
    @mousemove="wakeHud"
  >
    <!-- Loading -->
    <div
      v-if="loading"
      role="status"
      class="flex flex-1 flex-col items-center justify-center gap-3 font-mono text-xs uppercase tracking-wider text-fg-muted"
    >
      <Loader2 class="h-5 w-5 animate-spin text-accent" aria-hidden="true" />
      <span>Opening EPUB…</span>
    </div>

    <!-- Error -->
    <div v-else-if="error" class="dot-canvas flex flex-1 items-center justify-center p-6">
      <div class="press-frame w-full max-w-md space-y-4 p-6">
        <p class="section-stamp text-danger">EPUB // Load Failed</p>
        <p class="text-sm text-fg-muted">{{ error }}</p>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn-primary" @click="openEpub(false)">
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

    <!-- EPUB Stage -->
    <div
      v-show="!loading && !error"
      class="flex min-h-0 flex-1 items-center justify-center bg-canvas px-0 py-14 md:px-10 md:py-16"
    >
      <div
        ref="viewerEl"
        class="h-full w-full overflow-hidden bg-canvas transition-[max-width] duration-150"
        :style="maxWidthStyle"
      />
    </div>

    <!-- Desktop Margin Turn Zones (paginated) -->
    <button
      v-if="!loading && !error && (isFixedLayout || prefs.flow === 'paginated')"
      type="button"
      class="fixed inset-y-16 left-0 z-20 hidden w-16 items-center justify-start pl-2 text-fg-subtle opacity-0 transition-opacity hover:opacity-100 md:flex"
      aria-label="Previous page"
      @click="prevPage"
    >
      <span class="flex h-10 w-10 items-center justify-center rounded-[2px] border border-line-strong bg-surface/85">
        <ChevronLeft class="h-5 w-5" />
      </span>
    </button>
    <button
      v-if="!loading && !error && (isFixedLayout || prefs.flow === 'paginated')"
      type="button"
      class="fixed inset-y-16 right-0 z-20 hidden w-16 items-center justify-end pr-2 text-fg-subtle opacity-0 transition-opacity hover:opacity-100 md:flex"
      aria-label="Next page"
      @click="nextPage"
    >
      <span class="flex h-10 w-10 items-center justify-center rounded-[2px] border border-line-strong bg-surface/85">
        <ChevronRight class="h-5 w-5" />
      </span>
    </button>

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
        <FormatStamp format="epub" />
        <div class="min-w-0 max-w-[160px] sm:max-w-[300px]">
          <p class="truncate font-display text-xs font-bold uppercase leading-tight tracking-tight text-fg">
            {{ title || fileName }}
          </p>
          <p v-if="currentChapterLabel" class="truncate font-mono text-[9px] uppercase tracking-wider text-fg-subtle">
            {{ currentChapterLabel }}
          </p>
        </div>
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
          v-if="toc.length"
          type="button"
          class="btn-icon h-7 w-7"
          :class="showToc ? 'bg-elevated text-accent' : ''"
          aria-label="Table of contents"
          title="Chapters"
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
          aria-label="Typography settings"
          title="Appearance"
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

        <!-- Typography / Appearance Popover -->
        <div
          v-if="showSettings"
          class="absolute right-0 top-full mt-2 w-72 space-y-3.5 rounded-[2px] border border-line-strong bg-surface p-3.5 shadow-[4px_4px_0_var(--press-shadow)]"
        >
          <div
            v-if="isFixedLayout"
            class="rounded-[2px] border border-line bg-elevated px-2.5 py-2 font-mono text-[10px] uppercase tracking-wider text-fg-muted"
          >
            Fixed-layout EPUB detected — rendering native pages.
          </div>

          <template v-else>
            <div class="space-y-1.5">
              <p class="section-stamp text-[9px]">Typography</p>
              <div class="grid grid-cols-3 gap-1">
                <button
                  v-for="preset in (['serif', 'sans', 'publisher'] as const)"
                  :key="preset"
                  type="button"
                  class="rounded-[2px] border px-1.5 py-1.5 font-mono text-[9px] font-bold uppercase"
                  :class="
                    prefs.fontPreset === preset
                      ? 'border-accent bg-accent text-accent-fg'
                      : 'border-line bg-elevated text-fg-muted hover:text-fg'
                  "
                  @click="setFontPreset(preset)"
                >
                  {{ preset }}
                </button>
              </div>
            </div>

            <div class="space-y-1.5">
              <p class="section-stamp text-[9px]">Flow</p>
              <div class="grid grid-cols-2 gap-1.5">
                <button
                  type="button"
                  class="rounded-[2px] border px-2 py-1.5 font-mono text-[10px] font-bold uppercase"
                  :class="
                    prefs.flow === 'paginated'
                      ? 'border-accent bg-accent text-accent-fg'
                      : 'border-line bg-elevated text-fg-muted hover:text-fg'
                  "
                  @click="setFlowMode('paginated')"
                >
                  Paginated
                </button>
                <button
                  type="button"
                  class="rounded-[2px] border px-2 py-1.5 font-mono text-[10px] font-bold uppercase"
                  :class="
                    prefs.flow === 'scrolled'
                      ? 'border-accent bg-accent text-accent-fg'
                      : 'border-line bg-elevated text-fg-muted hover:text-fg'
                  "
                  @click="setFlowMode('scrolled')"
                >
                  Scroll
                </button>
              </div>
            </div>

            <div class="space-y-1.5">
              <div class="flex items-center justify-between">
                <p class="section-stamp text-[9px]">Font Size</p>
                <span class="font-mono text-[10px] font-bold text-fg tabular-nums">{{ prefs.fontSize }}%</span>
              </div>
              <div class="grid grid-cols-2 gap-1.5">
                <button type="button" class="btn-secondary h-7 text-[10px]" @click="adjustFontSize(-10)">
                  <Minus class="h-3 w-3" />
                  <span>A-</span>
                </button>
                <button type="button" class="btn-secondary h-7 text-[10px]" @click="adjustFontSize(10)">
                  <Plus class="h-3 w-3" />
                  <span>A+</span>
                </button>
              </div>
            </div>

            <div v-if="prefs.fontPreset !== 'publisher'" class="space-y-1.5">
              <div class="flex items-center justify-between">
                <p class="section-stamp text-[9px]">Line Height</p>
                <span class="font-mono text-[10px] font-bold text-fg tabular-nums">
                  {{ prefs.lineHeight.toFixed(2) }}
                </span>
              </div>
              <div class="grid grid-cols-2 gap-1.5">
                <button type="button" class="btn-secondary h-7 text-[10px]" @click="adjustLineHeight(-0.1)">
                  <Minus class="h-3 w-3" />
                </button>
                <button type="button" class="btn-secondary h-7 text-[10px]" @click="adjustLineHeight(0.1)">
                  <Plus class="h-3 w-3" />
                </button>
              </div>
            </div>

            <div class="space-y-1.5">
              <p class="section-stamp text-[9px]">Column Width</p>
              <div class="grid grid-cols-3 gap-1">
                <button
                  v-for="w in (['narrow', 'standard', 'wide'] as const)"
                  :key="w"
                  type="button"
                  class="rounded-[2px] border px-1.5 py-1.5 font-mono text-[9px] font-bold uppercase"
                  :class="
                    prefs.width === w
                      ? 'border-accent bg-accent text-accent-fg'
                      : 'border-line bg-elevated text-fg-muted hover:text-fg'
                  "
                  @click="setWidthMode(w)"
                >
                  {{ w }}
                </button>
              </div>
            </div>
          </template>
        </div>
      </div>
    </header>

    <!-- TOC Drawer -->
    <aside
      v-if="showToc && toc.length"
      class="fixed inset-y-0 left-0 z-50 flex w-72 max-w-[85vw] flex-col border-r-2 border-line-strong bg-surface shadow-[6px_0_24px_rgba(0,0,0,0.45)]"
      aria-label="Table of contents"
    >
      <div class="flex items-center justify-between border-b border-line-strong px-4 py-3">
        <span class="section-stamp text-fg">Chapters</span>
        <button type="button" class="btn-icon h-7 w-7" aria-label="Close chapters" @click="showToc = false">
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="flex-1 overflow-y-auto p-2">
        <button
          v-for="item in toc"
          :key="item.id"
          type="button"
          class="flex w-full items-center rounded-[2px] px-2.5 py-2 text-left text-xs transition-colors hover:bg-elevated"
          :class="
            currentHref && (currentHref.endsWith(item.href.split('#')[0] ?? '') || item.href.includes(currentHref))
              ? 'bg-accent-soft font-semibold text-accent'
              : 'text-fg'
          "
          :style="{ paddingLeft: `${10 + item.depth * 14}px` }"
          @click="jumpToToc(item.href)"
        >
          <span class="truncate">{{ item.label }}</span>
        </button>
      </div>
    </aside>

    <!-- Bottom HUD Bar -->
    <footer
      v-if="!loading && !error"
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
          aria-label="Previous"
          @click="prevPage"
        >
          <ChevronLeft class="h-4 w-4" />
        </button>

        <input
          type="range"
          min="0"
          max="100"
          :value="currentPercent"
          :disabled="!locationsReady"
          aria-label="Reading progress"
          class="reader-scrubber flex-1"
          :style="{ '--scrub-pct': `${currentPercent}%` }"
          @input="handleScrubberInput"
          @change="handleScrubberChange"
        />

        <span class="shrink-0 font-mono text-[11px] font-bold text-accent tabular-nums">
          {{ currentPercent }}%
        </span>

        <span
          v-if="isFixedLayout"
          class="hidden shrink-0 rounded-[1px] border border-line bg-elevated px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-fg-muted sm:inline"
        >
          FIXED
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
          aria-label="Next"
          @click="nextPage"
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
