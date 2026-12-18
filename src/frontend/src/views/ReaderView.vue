<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { ArrowLeft, BookOpen, ChevronRight, RefreshCw, WifiOff } from 'lucide-vue-next'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { storeToRefs } from 'pinia'
import { usePreferencesStore } from '../stores/preferences'
import { useChapterScroll, type ChapterDirection } from '../composables/useChapterScroll'
import { useMangaStore } from '../stores/manga'
import { compareManga } from '../utils/mangaMetadata'
import type { ChapterSummary } from '../types/api'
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

const route = useRoute()
const router = useRouter()
const preferencesStore = usePreferencesStore()
const { hasLoaded, rightToLeftSwipeForManga, scrollReadingForManga } = storeToRefs(preferencesStore)

const mangaStore = useMangaStore()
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
const infoLoaded = ref(Boolean(chapterFingerprint.value))
const localReady = ref(isLocalProbeSettled())
const localAndInfoReady = computed(() => localReady.value && (mangaId.value >= 0 || infoLoaded.value))
const readerReady = computed(() => hasLoaded.value && localAndInfoReady.value)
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
  localReady: localAndInfoReady,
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
    deviceOffline.value = info.online === false && !hasLocalChapter(chapterFingerprint.value)
    // Parsed siblings share a series name. Legacy folders use each title as the sort key.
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

const chapterButtons = computed(() => {
  const directions: ChapterDirection[] = []
  if (totalPages.value > 0) {
    if (currentPage.value < 2 && neighbors.value.previous) directions.push('previous')
    if (currentPage.value >= totalPages.value - 2 && neighbors.value.next) directions.push('next')
  }
  return rightToLeftSwipeForManga.value ? directions.reverse() : directions
})

async function openChapter(direction: ChapterDirection) {
  const chapter = neighbors.value[direction]
  if (!chapter || changingChapter.value) return
  changingChapter.value = true
  const page = direction === 'next' ? 0 : chapter.pageCount - 1
  try {
    const failure = await router.push({
      path: '/reader',
      query: { manga: chapter.id, page, total: chapter.pageCount },
    })
    if (!failure) void mangaStore.updateProgress(chapter.id, page)
  } finally {
    changingChapter.value = false
  }
}

const { edge, progress, direction, wheel, touchStart, touchMove, reset } = useChapterScroll(
  mobileScrollRef,
  rightToLeftSwipeForManga,
  (direction) => !!neighbors.value[direction],
  openChapter,
)

function isDesktopPointer() {
  return window.matchMedia('(min-width: 768px)').matches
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
  if (scrollReadingForManga.value || event.ctrlKey || event.metaKey || !event.deltaY) return
  if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) return
  event.preventDefault()

  // Treat a burst of trackpad momentum as a single page turn.
  const direction = Math.sign(event.deltaY)
  const continuing = direction === lastWheelDirection && event.timeStamp - lastWheelTime < 100
  lastWheelTime = event.timeStamp
  lastWheelDirection = direction
  if (continuing) return

  const page = currentPage.value + direction
  if (page < 0 || page >= totalPages.value) return
  resetDesktopZoom()
  commitPage(page, snapAfterPageChange)
}
</script>

<template>
  <div
    ref="readerRef"
    class="relative flex-1 flex flex-col bg-surface overflow-hidden overscroll-none"
    @wheel="handlePagedWheel"
  >
    <div
      v-if="deviceOffline"
      class="flex flex-1 items-center justify-center p-6"
    >
      <div
        class="w-full max-w-md space-y-5 border border-outline-variant/35 border-l-4 border-l-secondary bg-surface-container-low p-6 md:p-8"
      >
        <div class="flex items-center gap-2.5 font-mono text-[10px] font-bold uppercase tracking-[0.24em] text-secondary">
          <WifiOff class="h-4 w-4" aria-hidden="true" />
          DEVICE_OFFLINE
        </div>
        <div class="space-y-2">
          <h1 class="text-2xl font-black uppercase tracking-tight text-on-surface wrap-anywhere">
            {{ mangaTitleText || 'Chapter unavailable' }}
          </h1>
          <p class="text-sm leading-6 text-on-surface-variant">
            This chapter is stored on
            <strong class="text-on-surface">{{ deviceName || 'a synced device' }}</strong
            >, which is currently offline. Turn on that device and open Ohara, then retry.
          </p>
        </div>
        <div class="flex flex-wrap gap-2.5 pt-1">
          <button
            type="button"
            class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
            :disabled="retryingDevice"
            @click="retryDeviceConnection"
          >
            <RefreshCw
              class="h-3.5 w-3.5"
              :class="retryingDevice ? 'animate-spin' : ''"
              aria-hidden="true"
            />
            {{ retryingDevice ? 'Checking…' : 'Retry connection' }}
          </button>
          <RouterLink
            to="/library"
            class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
          >
            <ArrowLeft class="h-3.5 w-3.5" aria-hidden="true" />
            Back to library
          </RouterLink>
          <RouterLink
            to="/settings#pc-library"
            class="btn-ghost px-3 py-2.5 text-xs font-bold uppercase tracking-wider"
          >
            Check devices
          </RouterLink>
        </div>
      </div>
    </div>

    <template v-else>
    <div
      v-if="!scrollReadingForManga"
      class="md:hidden fixed inset-0 overflow-hidden bg-surface touch-none select-none"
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
          class="flex h-dvh w-screen shrink-0 items-center justify-center overflow-hidden bg-surface"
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
        class="pointer-events-none fixed inset-0 z-40 flex items-center justify-center bg-surface"
      >
        <div class="h-dvh w-screen animate-pulse bg-surface-container-lowest/40" />
      </div>

      <div
        class="fixed bottom-4 right-4 z-50 flex items-center gap-2 border border-outline-variant/40 bg-surface-container-lowest/85 px-2.5 py-1 font-mono text-xs font-bold tabular-nums text-on-surface backdrop-blur-sm"
        :style="{ marginBottom: 'env(safe-area-inset-bottom)' }"
      >
        <span>{{ currentPage + 1 }} <span class="text-outline">/</span> {{ totalPages }}</span>
        <span
          v-if="isServingLocally"
          class="inline-flex items-center gap-1.5 border-l border-outline-variant/35 pl-2 text-[10px] font-bold uppercase tracking-wider text-primary"
          :title="`Reading directly from ${activeLocalDeviceName} local disk`"
        >
          <span
            class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
            aria-hidden="true"
          />
          <span class="max-w-28 truncate">LOCAL · {{ activeLocalDeviceName }}</span>
        </span>
        <span
          v-else-if="mangaId < 0 && deviceName"
          class="inline-flex items-center gap-1.5 border-l border-outline-variant/35 pl-2 text-[10px] font-bold uppercase tracking-wider text-on-surface-variant"
          :title="`Streaming from ${deviceName}`"
        >
          <span
            class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
            aria-hidden="true"
          />
          <span class="max-w-28 truncate">{{ deviceName }}</span>
        </span>
      </div>
    </div>

    <!-- Scroll read mode (mobile + desktop) -->
    <div
      v-else
      ref="mobileScrollRef"
      class="fixed inset-0 overflow-y-auto bg-surface overscroll-contain select-none md:static md:flex-1 md:min-h-0"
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
        class="flex min-h-dvh w-full items-center justify-center bg-surface"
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
              ? 'md:relative md:z-60'
              : desktopZoomedPages.includes(mobilePage.page)
                ? 'md:relative md:z-50'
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
          class="flex h-dvh w-full items-center justify-center font-mono text-xs uppercase tracking-widest text-outline/50"
          aria-hidden="true"
        >
          PAGE {{ mobilePage.page + 1 }}
        </div>
      </div>

      <div
        class="fixed bottom-4 right-4 z-50 flex items-center gap-2 border border-outline-variant/40 bg-surface-container-lowest/85 px-2.5 py-1 font-mono text-xs font-bold tabular-nums text-on-surface backdrop-blur-sm"
        :style="{ marginBottom: 'env(safe-area-inset-bottom)' }"
      >
        <span>{{ currentPage + 1 }} <span class="text-outline">/</span> {{ totalPages }}</span>
        <span
          v-if="isServingLocally"
          class="inline-flex items-center gap-1.5 border-l border-outline-variant/35 pl-2 text-[10px] font-bold uppercase tracking-wider text-primary"
          :title="`Reading directly from ${activeLocalDeviceName} local disk`"
        >
          <span
            class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
            aria-hidden="true"
          />
          <span class="max-w-28 truncate">LOCAL · {{ activeLocalDeviceName }}</span>
        </span>
        <span
          v-else-if="mangaId < 0 && deviceName"
          class="inline-flex items-center gap-1.5 border-l border-outline-variant/35 pl-2 text-[10px] font-bold uppercase tracking-wider text-on-surface-variant"
          :title="`Streaming from ${deviceName}`"
        >
          <span
            class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
            aria-hidden="true"
          />
          <span class="max-w-28 truncate">{{ deviceName }}</span>
        </span>
      </div>
    </div>

    <div
      v-if="scrollReadingForManga && edge"
      role="status"
      class="pointer-events-none fixed inset-x-0 z-50 flex justify-center p-4 md:absolute"
      :class="edge === 'top' ? 'top-0' : 'bottom-0'"
    >
      <div
        class="border border-outline-variant/50 bg-surface-container-lowest/95 px-4 py-2.5 text-xs font-bold uppercase tracking-wider text-on-surface shadow-[0_12px_28px_rgba(0,0,0,0.5)] backdrop-blur-md"
      >
        <span class="motion-safe:animate-pulse"
          >Keep scrolling {{ edge === 'top' ? 'up' : 'down' }} for the {{ direction }} chapter</span
        >
        <div
          class="mt-2 h-0.5 origin-left bg-primary-container motion-safe:transition-transform"
          :style="{ transform: `scaleX(${progress})` }"
        />
      </div>
    </div>

    <div v-if="!scrollReadingForManga" class="hidden md:block flex-1 min-h-0 p-2 md:p-4">
      <div
        class="relative w-full h-full"
        @mousemove="updatePagedZoomOrigin(currentPage, $event)"
        @mouseleave="resetDesktopZoom"
      >
        <img
          :key="currentPage"
          :src="pageUrl"
          fetchpriority="high"
          decoding="async"
          :alt="`Page ${currentPage + 1}`"
          class="absolute inset-0 w-full h-full object-contain transition-transform duration-150 cursor-zoom-in"
          :class="desktopZoomedPages.includes(currentPage) ? 'cursor-zoom-out' : ''"
          :style="getDesktopImageStyle(currentPage)"
          @click="toggleDesktopZoom(currentPage, $event)"
          @load="onMainImageLoaded(currentPage)"
        />
        <div
          v-if="showPageSkeleton"
          class="pointer-events-none absolute inset-0 flex items-center justify-center bg-surface"
        >
          <div class="h-full w-full animate-pulse bg-surface-container-lowest/40" />
        </div>
      </div>
    </div>

    <nav
      aria-label="Reader navigation"
      v-if="hasLoaded && !scrollReadingForManga"
      class="fixed bottom-[calc(1rem+env(safe-area-inset-bottom))] left-3 z-50 flex items-center gap-1.5 md:bottom-auto md:left-auto md:right-6 md:top-[calc(5rem+env(safe-area-inset-top))] md:z-60 md:grid md:grid-cols-[auto_auto_3.625rem]"
    >
      <button
        v-for="direction in chapterButtons"
        :key="direction"
        type="button"
        :aria-label="direction === 'next' ? 'Next chapter' : 'Previous chapter'"
        :title="direction === 'next' ? 'Next chapter' : 'Previous chapter'"
        :disabled="changingChapter"
        class="group sharp-focus inline-flex h-11 items-center justify-center gap-1 border border-outline-variant/55 bg-surface-container-lowest/90 px-2.5 text-primary shadow-[0_10px_24px_rgba(0,0,0,0.45)] backdrop-blur-md transition-[background-color,border-color,color,transform] duration-150 hover:border-primary-container hover:bg-primary-container hover:text-on-primary-container active:translate-y-px disabled:opacity-40 md:row-start-1"
        :class="
          (direction === 'previous') !== rightToLeftSwipeForManga
            ? 'flex-row-reverse md:col-start-1'
            : 'md:col-start-3'
        "
        @click="openChapter(direction)"
      >
        <BookOpen aria-hidden="true" :size="19" :stroke-width="1.8" />
        <ChevronRight
          aria-hidden="true"
          :size="14"
          :stroke-width="2.5"
          class="motion-safe:transition-transform"
          :class="
            (direction === 'previous') !== rightToLeftSwipeForManga
              ? 'rotate-180 motion-safe:group-hover:-translate-x-0.5'
              : 'motion-safe:group-hover:translate-x-0.5'
          "
        />
      </button>
      <div
        class="hidden items-center gap-1 border border-outline-variant/55 bg-surface-container-lowest/90 p-1 shadow-[0_12px_32px_rgba(0,0,0,0.5)] backdrop-blur-md md:col-start-2 md:row-start-1 md:flex"
      >
        <button
          type="button"
          class="group sharp-focus flex min-h-9 items-center gap-0.5 border border-transparent bg-surface-container-low px-2.5 py-1.5 text-[10px] font-black uppercase tracking-[0.14em] text-on-surface transition-[background-color,border-color,color,transform] duration-150 enabled:hover:border-primary-container enabled:hover:bg-primary-container enabled:hover:text-on-primary-container enabled:active:translate-y-px disabled:opacity-30 sm:px-3 md:px-3.5 md:text-[11px]"
          :disabled="!hasVisualLeft"
          @click="goVisualLeft(snapAfterPageChange)"
        >
          <span
            class="material-symbols-outlined text-sm transition-transform duration-150 group-enabled:group-hover:-translate-x-0.5"
            aria-hidden="true"
            >chevron_left</span
          >
          {{ visualLeftLabel }}
        </button>

        <div
          class="flex min-h-9 items-center gap-1.5 bg-surface px-2.5 py-1.5 font-mono tabular-nums sm:gap-2 sm:px-3 md:gap-2.5 md:px-3.5"
        >
          <span
            class="text-[8px] font-bold uppercase tracking-widest text-outline sm:text-[9px] md:text-[10px]"
          >
            PAGE
          </span>
          <span class="text-xs font-bold tracking-tighter text-primary">
            {{ currentPage + 1 }}
          </span>
          <span class="text-outline-variant">/</span>
          <span class="text-xs font-bold tracking-tighter text-on-surface">{{ totalPages }}</span>
          <span
            v-if="isServingLocally"
            class="hidden items-center gap-1.5 border-l border-outline-variant/30 pl-2 text-[9px] font-bold uppercase tracking-wider text-primary sm:inline-flex"
            :title="`Reading directly from ${activeLocalDeviceName} local disk`"
          >
            <span
              class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
              aria-hidden="true"
            />
            <span class="max-w-32 truncate">LOCAL · {{ activeLocalDeviceName }}</span>
          </span>
          <span
            v-else-if="mangaId < 0 && deviceName"
            class="hidden items-center gap-1.5 border-l border-outline-variant/30 pl-2 text-[9px] font-bold uppercase tracking-wider text-on-surface-variant sm:inline-flex"
            :title="`Streaming from ${deviceName}`"
          >
            <span
              class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
              aria-hidden="true"
            />
            <span class="max-w-28 truncate">{{ deviceName }}</span>
          </span>
        </div>

        <button
          type="button"
          class="group sharp-focus flex min-h-9 items-center gap-0.5 border border-transparent bg-surface-container-low px-2.5 py-1.5 text-[10px] font-black uppercase tracking-[0.14em] text-on-surface transition-[background-color,border-color,color,transform] duration-150 enabled:hover:border-primary-container enabled:hover:bg-primary-container enabled:hover:text-on-primary-container enabled:active:translate-y-px disabled:opacity-30 sm:px-3 md:px-3.5 md:text-[11px]"
          :disabled="!hasVisualRight"
          @click="goVisualRight(snapAfterPageChange)"
        >
          {{ visualRightLabel }}
          <span
            class="material-symbols-outlined text-sm transition-transform duration-150 group-enabled:group-hover:translate-x-0.5"
            aria-hidden="true"
            >chevron_right</span
          >
        </button>
      </div>
    </nav>
    </template>
  </div>
</template>
