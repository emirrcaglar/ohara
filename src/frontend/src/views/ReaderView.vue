<script setup lang="ts">
import { ref, computed, onBeforeUnmount, onMounted, watch } from 'vue'
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  Moon,
  RefreshCw,
  SlidersHorizontal,
  Sun,
  WifiOff,
} from 'lucide-vue-next'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { useAuthStore } from '../stores/auth'
import { usePreferencesStore } from '../stores/preferences'
import { useUploadStore } from '../stores/upload'
import DeviceUploadButton from '../components/ui/DeviceUploadButton.vue'
import { useChapterScroll, type ChapterDirection } from '../composables/useChapterScroll'
import { useMangaStore } from '../stores/manga'
import { useTheme } from '../composables/useTheme'
import { compareManga } from '../utils/mangaMetadata'
import { getMediaFormat, type ChapterSummary, type MediaFormat } from '../types/api'
import { getMangaPageUrl } from '../api/manga'
import {
  getLocalDeviceName,
  hasLocalChapter,
  isLocalProbeSettled,
  probeLocalBridge,
} from '../api/localBridge'
import { useReaderSetup } from '../composables/useReaderSetup'
import { useDesktopReaderZoom } from '../composables/useDesktopReaderZoom'
import { useReaderScrollPages } from '../composables/useReaderScrollPages'
import PdfReader from '../components/reader/PdfReader.vue'
import EpubReader from '../components/reader/EpubReader.vue'

const route = useRoute()
const router = useRouter()
const preferencesStore = usePreferencesStore()
const { hasLoaded, rightToLeftSwipeForManga, scrollReadingForManga } = storeToRefs(preferencesStore)
const { isLight, toggleTheme } = useTheme()

const authStore = useAuthStore()
const mangaStore = useMangaStore()
const uploadStore = useUploadStore()
const mangaId = computed(() => Number(route.query.manga))
const totalPages = ref(Number(route.query.total) || 0)
const chapters = ref<ChapterSummary[]>([])
const changingChapter = ref(false)
const deviceOffline = ref(false)
const deviceName = ref('')
const mangaTitleText = ref('')
const retryingDevice = ref(false)
const chapterFingerprint = ref(
  mangaStore.items.find((item) => item.id === mangaId.value)?.fingerprint ?? '',
)
const folderId = ref<number | null>(
  mangaStore.items.find((item) => item.id === mangaId.value)?.folderId ?? null,
)
const backLibraryTarget = computed(() =>
  folderId.value != null
    ? { path: '/library', query: { folder: String(folderId.value) } }
    : '/library',
)
const initialLocation = ref(
  mangaStore.items.find((item) => item.id === mangaId.value)?.location ?? '',
)
const detectedFormat = ref<MediaFormat | null>(
  (() => {
    const qf = typeof route.query.format === 'string' ? route.query.format.toLowerCase() : ''
    if (qf === 'cbz' || qf === 'epub' || qf === 'pdf') return qf
    const fromStore = mangaStore.items.find((item) => item.id === mangaId.value)
    return fromStore ? getMediaFormat(fromStore) : null
  })(),
)
const infoLoaded = ref(Boolean(chapterFingerprint.value && detectedFormat.value))
const localReady = ref(isLocalProbeSettled())
const activeFormat = computed<MediaFormat>(() => detectedFormat.value ?? 'cbz')
const formatResolved = computed(() => detectedFormat.value !== null || infoLoaded.value)
const localAndInfoReady = computed(
  () => localReady.value && (mangaId.value >= 0 || infoLoaded.value),
)
const cbzLocalReady = computed(
  () => formatResolved.value && activeFormat.value === 'cbz' && localAndInfoReady.value,
)
const readerReady = computed(
  () => hasLoaded.value && cbzLocalReady.value,
)
const isServingLocally = computed(() => hasLocalChapter(chapterFingerprint.value))
const activeLocalDeviceName = computed(() => getLocalDeviceName() || deviceName.value || 'This PC')

void probeLocalBridge().finally(() => {
  localReady.value = true
})

const pageUrl = computed(() => getPageSrc(currentPage.value))

function getPageUrl(page: number) {
  return getMangaPageUrl(mangaId.value, page)
}

const {
  readerRef,
  currentPage,
  hasVisualLeft,
  hasVisualRight,
  visualLeftLabel,
  visualRightLabel,
  getVisualPageIndex,
  goVisualLeft,
  goVisualRight,
  commitPage,
  getPageSrc,
  getMobilePageSrc,
  showPageSkeleton,
  onMainImageLoaded,
  currentImageStyle,
  snapAfterPageChange,
  handleTouchStart,
  handleTouchMove,
  handleTouchEnd,
  mobileTrackStyle,
  mobileReaderClass,
  chromeVisible,
} = useReaderSetup({
  mangaId,
  totalPages,
  initialPage: Number(route.query.page) || 0,
  rightToLeftSwipe: rightToLeftSwipeForManga,
  scrollReadingForManga,
  fingerprint: chapterFingerprint,
  localReady: cbzLocalReady,
  router,
  getPageUrl,
})

const {
  mobileScrollRef,
  mobileScrollPageRefs,
  mobilePages,
  mobileScrollPages,
  setMobileScrollPageRef,
  markScrollPageLoaded,
} = useReaderScrollPages({
  totalPages,
  currentPage,
  scrollReadingForManga,
  ready: readerReady,
  fingerprint: chapterFingerprint,
  getVisualPageIndex,
  getMobilePageSrc,
  getPageUrl,
  commitPage,
})

const showQuickSettings = ref(false)
const hudHovered = ref(false)
const desktopHudActive = ref(true)
const savingPref = ref(false)
let hudHideTimer: ReturnType<typeof setTimeout> | undefined

function scheduleHudHide() {
  clearTimeout(hudHideTimer)
  hudHideTimer = setTimeout(() => {
    if (!hudHovered.value && !showQuickSettings.value) {
      desktopHudActive.value = false
    }
  }, 2400)
}

function wakeDesktopHud() {
  if (!isDesktopPointer()) return
  desktopHudActive.value = true
  scheduleHudHide()
}

const isHudVisible = computed(() => {
  if (showQuickSettings.value || hudHovered.value) return true
  return isDesktopPointer() ? desktopHudActive.value : chromeVisible.value
})

const SEGMENTS = 10
const filledSegments = computed(() => {
  if (totalPages.value <= 0) return 0
  return Math.max(1, Math.round(((currentPage.value + 1) / totalPages.value) * SEGMENTS))
})
const progressPercent = computed(() =>
  totalPages.value > 0
    ? Math.min(100, Math.round(((currentPage.value + 1) / totalPages.value) * 100))
    : 0,
)
const isRtlProgress = computed(
  () => rightToLeftSwipeForManga.value && !scrollReadingForManga.value,
)

function handleReaderKeydown(event: KeyboardEvent) {
  if (activeFormat.value !== 'cbz') return
  if (event.key === 'h' || event.key === 'H') {
    if (isDesktopPointer()) {
      desktopHudActive.value = !desktopHudActive.value
      if (desktopHudActive.value) scheduleHudHide()
    } else {
      chromeVisible.value = !chromeVisible.value
    }
  } else if (event.key === 'Escape' && showQuickSettings.value) {
    showQuickSettings.value = false
  }
}

async function toggleScrollMode() {
  if (savingPref.value) return
  savingPref.value = true
  try {
    await preferencesStore.setScrollReadingForManga(!scrollReadingForManga.value)
  } catch {
    // Store rolls back on failure.
  } finally {
    savingPref.value = false
  }
}

async function toggleRtlMode() {
  if (savingPref.value || scrollReadingForManga.value) return
  savingPref.value = true
  try {
    await preferencesStore.setRightToLeftSwipeForManga(!rightToLeftSwipeForManga.value)
  } catch {
    // Store rolls back on failure.
  } finally {
    savingPref.value = false
  }
}

async function loadMangaInfo() {
  const fromStore = mangaStore.items.find((item) => item.id === mangaId.value)?.fingerprint
  if (fromStore) {
    chapterFingerprint.value = fromStore
    infoLoaded.value = true
  }
  try {
    const info = await mangaStore.getMangaInfo(mangaId.value)
    if (!info) return
    totalPages.value = info.pageCount
    mangaTitleText.value = info.title || info.fileName
    deviceName.value = info.deviceName ?? ''
    if (info.fingerprint) chapterFingerprint.value = info.fingerprint
    if (info.location) initialLocation.value = info.location
    folderId.value = info.folderId ?? null
    detectedFormat.value = getMediaFormat(info)
    deviceOffline.value = info.online === false && !hasLocalChapter(chapterFingerprint.value)
    chapters.value = (info.chapters ?? [])
      .map((chapter) => ({
        ...chapter,
        seriesTitle: info.seriesTitle,
      }))
      .sort(compareManga)
  } finally {
    infoLoaded.value = true
  }
}

async function retryDeviceConnection() {
  retryingDevice.value = true
  try {
    await loadMangaInfo()
  } finally {
    retryingDevice.value = false
  }
}

onMounted(() => {
  void loadMangaInfo()
  scheduleHudHide()
  window.addEventListener('keydown', handleReaderKeydown)
})

onBeforeUnmount(() => {
  clearTimeout(hudHideTimer)
  window.removeEventListener('keydown', handleReaderKeydown)
})

watch(mangaId, () => {
  void loadMangaInfo()
})

const neighbors = computed(() => {
  const index = chapters.value.findIndex((chapter) => chapter.id === mangaId.value)
  return {
    previous: chapters.value[index - 1],
    next: index >= 0 ? chapters.value[index + 1] : undefined,
  }
})

async function openChapter(direction: ChapterDirection) {
  const chapter = neighbors.value[direction]
  if (!chapter || changingChapter.value) return
  changingChapter.value = true
  const page = direction === 'next' ? 0 : chapter.pageCount - 1
  try {
    const failure = await router.push({
      path: '/reader',
      query: { manga: chapter.id, page, total: chapter.pageCount, format: getMediaFormat(chapter) },
    })
    if (!failure) void mangaStore.updateProgress(chapter.id, page)
  } finally {
    changingChapter.value = false
  }
}

const { edge, progress, direction, wheel, touchStart, touchMove, reset } = useChapterScroll(
  mobileScrollRef,
  (dir) => !!neighbors.value[dir],
  openChapter,
)

function isDesktopPointer() {
  return typeof window !== 'undefined' && window.matchMedia('(min-width: 768px)').matches
}

function toggleMobileChrome() {
  if (isDesktopPointer()) return
  chromeVisible.value = !chromeVisible.value
}

const {
  desktopZoomedPages,
  desktopZoomEnabled,
  activeDesktopZoomPage,
  getDesktopImageStyle,
  getScrollPageClass,
  toggleDesktopZoom,
  resetDesktopZoom,
  updateZoomOriginForPage,
  updatePagedZoomOrigin,
  onScrollPageMouseLeave,
  handleScrollPageImageEnter,
  handleScrollAreaMouseMove,
  handleScrollAreaMouseLeave,
} = useDesktopReaderZoom({
  mobileScrollRef,
  mobileScrollPageRefs,
  mobileScrollPages,
})

let lastWheelTime = -Infinity
let lastWheelDirection = 0

function handlePagedWheel(event: WheelEvent) {
  if (activeFormat.value !== 'cbz') return
  if (scrollReadingForManga.value || event.ctrlKey || event.metaKey || !event.deltaY) return
  if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) return
  event.preventDefault()

  const dir = Math.sign(event.deltaY)
  const continuing = dir === lastWheelDirection && event.timeStamp - lastWheelTime < 100
  lastWheelTime = event.timeStamp
  lastWheelDirection = dir
  if (continuing) return

  const page = currentPage.value + dir
  if (page < 0 || page >= totalPages.value) return
  resetDesktopZoom()
  commitPage(page, snapAfterPageChange)
}
</script>

<template>
  <div
    ref="readerRef"
    class="relative flex h-dvh w-full flex-col overflow-hidden overscroll-none bg-canvas"
    @wheel="handlePagedWheel"
    @mousemove="wakeDesktopHud"
  >
    <!-- Offline State -->
    <div v-if="deviceOffline" class="dot-canvas flex flex-1 items-center justify-center p-6">
      <div class="press-frame w-full max-w-md space-y-5 p-6">
        <div class="flex items-center gap-2 font-mono text-xs font-bold uppercase tracking-wider text-accent">
          <WifiOff class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
          <span>Device Offline</span>
        </div>
        <div class="space-y-1.5">
          <h1 class="break-words font-display text-xl font-bold uppercase text-fg">
            {{ mangaTitleText || 'Chapter unavailable' }}
          </h1>
          <p class="text-sm leading-relaxed text-fg-muted">
            This chapter is stored on
            <strong class="font-semibold text-fg">{{ deviceName || 'a synced device' }}</strong>,
            which is currently offline. Turn on that device and open Ohara, then retry.
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            type="button"
            class="btn-primary"
            :disabled="retryingDevice"
            @click="retryDeviceConnection"
          >
            <RefreshCw
              class="h-3.5 w-3.5"
              :class="retryingDevice ? 'animate-spin' : ''"
              :stroke-width="2"
              aria-hidden="true"
            />
            <span>{{ retryingDevice ? 'Checking…' : 'Retry' }}</span>
          </button>
          <RouterLink :to="backLibraryTarget" class="btn-secondary">
            <ArrowLeft class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <span>Library</span>
          </RouterLink>
          <RouterLink to="/settings#pc-library" class="btn-ghost">Devices</RouterLink>
        </div>
      </div>
    </div>

    <!-- Format-specific Readers -->
    <div v-else-if="!formatResolved" role="status" class="flex flex-1 items-center justify-center bg-canvas font-mono text-xs uppercase tracking-wider text-fg-muted">
      Loading…
    </div>

    <PdfReader
      v-else-if="activeFormat === 'pdf'"
      :manga-id="mangaId"
      :title="mangaTitleText"
      :file-name="mangaTitleText"
      :fingerprint="chapterFingerprint"
      :initial-page="Number(route.query.page) || 0"
      :total-pages="totalPages"
      :device-name="activeLocalDeviceName"
      :is-local="isServingLocally"
      :can-upload-to-server="!authStore.user?.lan && mangaId < 0"
      :back-to="backLibraryTarget"
    />

    <EpubReader
      v-else-if="activeFormat === 'epub'"
      :manga-id="mangaId"
      :title="mangaTitleText"
      :file-name="mangaTitleText"
      :fingerprint="chapterFingerprint"
      :initial-page="Number(route.query.page) || 0"
      :initial-location="initialLocation"
      :device-name="activeLocalDeviceName"
      :is-local="isServingLocally"
      :can-upload-to-server="!authStore.user?.lan && mangaId < 0"
      :back-to="backLibraryTarget"
    />

    <template v-else>
      <!-- Mobile Paged Mode -->
      <div
        v-if="!scrollReadingForManga"
        class="md:hidden fixed inset-0 overflow-hidden bg-canvas touch-none select-none"
        :class="mobileReaderClass"
        @touchstart="handleTouchStart"
        @touchmove="handleTouchMove"
        @touchend="handleTouchEnd"
        @touchcancel="handleTouchEnd"
      >
        <div class="flex h-dvh will-change-transform" :style="mobileTrackStyle">
          <div
            v-for="mobilePage in mobilePages"
            :key="mobilePage.page"
            class="flex h-dvh w-screen shrink-0 items-center justify-center overflow-hidden bg-canvas"
          >
            <img
              v-if="mobilePage.src"
              :src="mobilePage.src"
              :alt="`Page ${mobilePage.page + 1}`"
              class="h-dvh w-screen object-contain will-change-transform select-none"
              :class="mobilePage.page === currentPage ? 'transition-transform duration-150' : ''"
              :style="mobilePage.page === currentPage ? currentImageStyle : undefined"
              draggable="false"
              :fetchpriority="mobilePage.page === currentPage ? 'high' : 'low'"
              decoding="async"
              @load="onMainImageLoaded(mobilePage.page)"
            />
          </div>
        </div>

        <div
          v-if="showPageSkeleton"
          class="pointer-events-none fixed inset-0 z-30 flex items-center justify-center bg-canvas"
        >
          <div class="h-dvh w-screen animate-pulse bg-surface/60" />
        </div>
      </div>

      <!-- Unified Scroll Mode -->
      <div
        v-else
        ref="mobileScrollRef"
        class="fixed inset-0 overflow-y-auto bg-canvas overscroll-contain select-none md:static md:min-h-0 md:flex-1"
        :class="mobileReaderClass"
        @click="toggleMobileChrome"
        @wheel.passive="wheel"
        @touchstart.passive="touchStart"
        @touchmove.passive="touchMove"
        @touchend="reset"
        @touchcancel="reset"
        @mousemove="handleScrollAreaMouseMove"
        @mouseleave="handleScrollAreaMouseLeave"
      >
        <div
          v-for="(mobilePage, index) in mobileScrollPages"
          :key="mobilePage.page"
          :ref="(el) => setMobileScrollPageRef(el, index)"
          :data-page="mobilePage.page"
          class="flex min-h-dvh w-full items-center justify-center bg-canvas"
          :class="getScrollPageClass(mobilePage.page)"
          @mousemove="updateZoomOriginForPage(mobilePage.page, $event)"
          @mouseleave="onScrollPageMouseLeave(mobilePage.page)"
        >
          <img
            v-if="mobilePage.src"
            :src="mobilePage.src"
            :alt="`Page ${mobilePage.page + 1}`"
            class="min-h-0 w-full max-w-full object-contain select-none transition-transform duration-150 md:h-auto md:max-h-dvh md:w-auto md:cursor-zoom-in"
            :class="[
              desktopZoomEnabled ? 'md:cursor-zoom-out' : '',
              activeDesktopZoomPage === mobilePage.page
                ? 'md:relative md:z-40'
                : desktopZoomedPages.includes(mobilePage.page)
                  ? 'md:relative md:z-30'
                  : '',
            ]"
            :style="getDesktopImageStyle(mobilePage.page)"
            loading="eager"
            :fetchpriority="mobilePage.page === currentPage ? 'high' : 'low'"
            decoding="async"
            draggable="false"
            @mouseenter="handleScrollPageImageEnter(mobilePage.page, $event)"
            @click="toggleDesktopZoom(mobilePage.page, $event)"
            @mousemove="updateZoomOriginForPage(mobilePage.page, $event)"
            @load="
              () => {
                markScrollPageLoaded(mobilePage.page)
                onMainImageLoaded(mobilePage.page)
              }
            "
          />
          <div
            v-else
            class="flex h-dvh w-full items-center justify-center font-mono text-xs uppercase tracking-widest text-fg-subtle"
            aria-hidden="true"
          >
            PAGE {{ mobilePage.page + 1 }}
          </div>
        </div>
      </div>

      <!-- Desktop Paged Mode -->
      <div v-if="!scrollReadingForManga" class="hidden min-h-0 flex-1 md:block">
        <div
          class="relative h-full w-full"
          @mousemove="updatePagedZoomOrigin(currentPage, $event)"
          @mouseleave="resetDesktopZoom"
        >
          <img
            :key="currentPage"
            :src="pageUrl"
            fetchpriority="high"
            decoding="async"
            :alt="`Page ${currentPage + 1}`"
            class="absolute inset-0 h-full w-full cursor-zoom-in object-contain p-2 transition-transform duration-150"
            :class="desktopZoomedPages.includes(currentPage) ? 'cursor-zoom-out' : ''"
            :style="getDesktopImageStyle(currentPage)"
            @click="toggleDesktopZoom(currentPage, $event)"
            @load="onMainImageLoaded(currentPage)"
          />
          <div
            v-if="showPageSkeleton"
            class="pointer-events-none absolute inset-0 flex items-center justify-center bg-canvas"
          >
            <div class="h-full w-full animate-pulse bg-surface/60" />
          </div>
        </div>
      </div>

      <!-- Overscroll Chapter Jump Indicator -->
      <div
        v-if="scrollReadingForManga && edge"
        role="status"
        class="pointer-events-none fixed inset-x-0 z-50 flex justify-center p-4"
        :class="edge === 'top' ? 'top-14' : 'bottom-16'"
      >
        <div class="press-frame px-4 py-2.5 font-mono text-xs font-bold uppercase tracking-wider text-fg">
          <span>Keep scrolling {{ edge === 'top' ? 'up' : 'down' }} → {{ direction }} chapter</span>
          <div
            class="mt-2 h-1 origin-left bg-accent transition-transform"
            :style="{ transform: `scaleX(${progress})` }"
          />
        </div>
      </div>

      <!-- Auto-hiding Industrial Top HUD -->
      <header
        class="fixed inset-x-0 top-0 z-50 transition-all duration-200"
        :class="
          isHudVisible
            ? 'translate-y-0 opacity-100'
            : 'pointer-events-none -translate-y-2 opacity-0'
        "
        @mouseenter="hudHovered = true"
        @mouseleave="
          () => {
            hudHovered = false
            scheduleHudHide()
          }
        "
        @click.stop
      >
        <div
          class="flex h-13 items-center justify-between gap-3 border-b-2 border-line-strong bg-surface/95 px-3 pt-[env(safe-area-inset-top)] backdrop-blur-md md:px-5"
        >
          <div class="flex min-w-0 items-center gap-2.5">
            <RouterLink
              :to="backLibraryTarget"
              class="btn-icon h-8 w-8 shrink-0"
              aria-label="Back to library"
              title="Back to library"
            >
              <ArrowLeft class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
            </RouterLink>
            <span class="h-2 w-2 shrink-0 rounded-full led-accent" aria-hidden="true" />
            <p class="truncate font-display text-sm font-bold uppercase tracking-tight text-fg" :title="mangaTitleText">
              {{ mangaTitleText || 'Reader' }}
            </p>
          </div>

          <div class="relative flex shrink-0 items-center gap-1.5">
            <button
              v-if="neighbors.previous"
              type="button"
              class="btn-ghost h-8 px-2 text-[11px]"
              :disabled="changingChapter"
              aria-label="Previous chapter"
              title="Previous chapter"
              @click="openChapter('previous')"
            >
              <ChevronLeft class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
              <span class="hidden sm:inline">Prev</span>
            </button>

            <button
              v-if="neighbors.next"
              type="button"
              class="btn-ghost h-8 px-2 text-[11px]"
              :disabled="changingChapter"
              aria-label="Next chapter"
              title="Next chapter"
              @click="openChapter('next')"
            >
              <span class="hidden sm:inline">Next</span>
              <ChevronRight class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            </button>

            <DeviceUploadButton
              v-if="!authStore.user?.lan && mangaId < 0 && !deviceOffline"
              :manga-id="mangaId"
              :fingerprint="chapterFingerprint || undefined"
              :title="mangaTitleText || 'chapter'"
              label="Upload"
              @open-transfers="uploadStore.openPanel()"
            />

            <button
              type="button"
              class="btn-icon h-8 w-8"
              :class="showQuickSettings ? 'border-accent bg-accent text-accent-fg' : ''"
              aria-label="Reader settings"
              aria-haspopup="menu"
              :aria-expanded="showQuickSettings"
              @click="showQuickSettings = !showQuickSettings"
            >
              <SlidersHorizontal class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
            </button>

            <!-- Quick Hardware Controls Popover -->
            <Transition name="menu-pop">
              <div
                v-if="showQuickSettings"
                class="press-frame absolute right-0 top-[calc(100%+8px)] w-64 space-y-2 p-3"
              >
                <p class="section-stamp px-1">Reader Controls</p>

                <button
                  type="button"
                  role="switch"
                  :aria-checked="scrollReadingForManga"
                  :disabled="savingPref"
                  class="focus-ring flex w-full items-center justify-between gap-3 rounded-[2px] px-2 py-2 text-left font-mono text-xs font-semibold uppercase text-fg transition-colors hover:bg-elevated disabled:opacity-50"
                  @click="toggleScrollMode"
                >
                  <span>Scroll mode</span>
                  <span class="hw-switch" :data-on="scrollReadingForManga">
                    <span class="hw-switch-thumb" />
                  </span>
                </button>

                <button
                  type="button"
                  role="switch"
                  :aria-checked="rightToLeftSwipeForManga"
                  :disabled="savingPref || scrollReadingForManga"
                  class="focus-ring flex w-full items-center justify-between gap-3 rounded-[2px] px-2 py-2 text-left font-mono text-xs font-semibold uppercase text-fg transition-colors hover:bg-elevated disabled:opacity-40"
                  @click="toggleRtlMode"
                >
                  <span>RTL direction</span>
                  <span
                    class="hw-switch"
                    :data-on="rightToLeftSwipeForManga && !scrollReadingForManga"
                  >
                    <span class="hw-switch-thumb" />
                  </span>
                </button>

                <div class="border-t border-line pt-2">
                  <button
                    type="button"
                    class="focus-ring flex w-full items-center justify-between gap-3 rounded-[2px] px-2 py-2 text-left font-mono text-xs font-semibold uppercase text-fg transition-colors hover:bg-elevated"
                    @click="toggleTheme"
                  >
                    <span>Surface</span>
                    <span class="inline-flex items-center gap-1.5 text-accent">
                      <Sun v-if="isLight" class="h-3.5 w-3.5" aria-hidden="true" />
                      <Moon v-else class="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{{ isLight ? 'Light' : 'Dark' }}</span>
                    </span>
                  </button>
                </div>
              </div>
            </Transition>
          </div>
        </div>
      </header>

      <!-- Auto-hiding Industrial Bottom HUD -->
      <nav
        aria-label="Reader navigation"
        class="fixed inset-x-0 bottom-0 z-50 flex justify-center px-3 pb-[calc(0.875rem+env(safe-area-inset-bottom))] transition-all duration-200"
        :class="
          isHudVisible
            ? 'translate-y-0 opacity-100'
            : 'pointer-events-none translate-y-2 opacity-0'
        "
        @mouseenter="hudHovered = true"
        @mouseleave="
          () => {
            hudHovered = false
            scheduleHudHide()
          }
        "
        @click.stop
      >
        <div class="press-frame relative flex items-center gap-2 overflow-hidden px-2 py-1.5">
          <button
            v-if="hasLoaded && !scrollReadingForManga"
            type="button"
            class="btn-ghost h-8 px-2 text-[11px]"
            :disabled="!hasVisualLeft"
            :aria-label="visualLeftLabel"
            @click="goVisualLeft(snapAfterPageChange)"
          >
            <ChevronLeft class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
            <span class="hidden sm:inline">{{ visualLeftLabel }}</span>
          </button>

          <div class="flex items-center gap-3 px-2 font-mono text-xs font-bold tabular-nums">
            <span class="text-fg">
              <span class="text-accent">{{ String(currentPage + 1).padStart(2, '0') }}</span>
              <span class="text-fg-subtle"> / </span>
              <span>{{ String(totalPages).padStart(2, '0') }}</span>
            </span>

            <!-- Mini segmented gauge (fills right-to-left in RTL paged mode) -->
            <div class="hidden grid-cols-10 gap-0.5 sm:grid" aria-hidden="true">
              <span
                v-for="seg in SEGMENTS"
                :key="seg"
                class="h-2 w-1.5 rounded-[1px]"
                :class="
                  (isRtlProgress ? SEGMENTS - seg + 1 <= filledSegments : seg <= filledSegments)
                    ? 'bg-accent'
                    : 'bg-subtle'
                "
              />
            </div>

            <span
              v-if="isServingLocally"
              class="inline-flex items-center gap-1.5 border-l border-line pl-2.5 text-[10px] uppercase tracking-wider text-fg-muted"
              :title="`Reading directly from ${activeLocalDeviceName} local disk`"
            >
              <span class="h-1.5 w-1.5 rounded-full led-online" aria-hidden="true" />
              <span class="max-w-24 truncate">LOCAL</span>
            </span>
            <span
              v-else-if="mangaId < 0 && deviceName"
              class="inline-flex items-center gap-1.5 border-l border-line pl-2.5 text-[10px] uppercase tracking-wider text-fg-muted"
              :title="`Streaming from ${deviceName}`"
            >
              <span class="h-1.5 w-1.5 rounded-full led-online" aria-hidden="true" />
              <span class="max-w-24 truncate">{{ deviceName }}</span>
            </span>
          </div>

          <button
            v-if="hasLoaded && !scrollReadingForManga"
            type="button"
            class="btn-ghost h-8 px-2 text-[11px]"
            :disabled="!hasVisualRight"
            :aria-label="visualRightLabel"
            @click="goVisualRight(snapAfterPageChange)"
          >
            <span class="hidden sm:inline">{{ visualRightLabel }}</span>
            <ChevronRight class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
          </button>

          <!-- Mobile bottom progress rail (fills right-to-left in RTL mode) -->
          <div
            class="pointer-events-none absolute inset-x-0 bottom-0 flex h-[2.5px] bg-subtle sm:hidden"
            :class="isRtlProgress ? 'justify-end' : 'justify-start'"
            aria-hidden="true"
          >
            <div class="h-full bg-accent transition-[width] duration-150" :style="{ width: `${progressPercent}%` }" />
          </div>
        </div>
      </nav>
    </template>
  </div>
</template>
