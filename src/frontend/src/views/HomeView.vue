<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ArrowRight, BookOpen, History, RefreshCw, WifiOff, X } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { fetchMangaLibrary, getMangaCoverUrl, hideMangaFromHome } from '../api/manga'
import { fetchLANHistory, hideLANHistory, type LANReadingHistory } from '../api/lan'
import { useAuthStore } from '../stores/auth'
import type { MangaRow } from '../types/api'
import { mangaTitle, mangaSubtitle } from '../utils/mangaMetadata'

type HistoryChapter = MangaRow & { lanFingerprint?: string }

const auth = useAuthStore()
const library = ref<HistoryChapter[]>([])
const chapters = computed(() =>
  library.value
    .filter(
      (chapter): chapter is HistoryChapter & { updatedAt: string } =>
        chapter.pageCount > 0 &&
        !chapter.hiddenFromHome &&
        typeof chapter.updatedAt === 'string' &&
        Number.isFinite(Date.parse(chapter.updatedAt)),
    )
    .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt) || b.id - a.id)
    .slice(0, 24),
)
const loading = ref(true)
const error = ref(false)
const removing = ref(new Set<number>())
const removalError = ref('')
const failedCovers = ref(new Set<number>())
const latest = computed(() => chapters.value[0])
const earlier = computed(() => chapters.value.slice(1))
const dateFormatter = new Intl.DateTimeFormat(undefined, {
  dateStyle: 'medium',
  timeStyle: 'short',
})

function localHistoryChapter(entry: LANReadingHistory, index: number): HistoryChapter {
  return {
    id: -index - 1,
    lanFingerprint: entry.fingerprint,
    folderId: null,
    title: entry.seriesTitle,
    seriesTitle: entry.seriesTitle,
    fileName: entry.filename,
    metadata: entry.metadata,
    parserVersion: '',
    path: '',
    pageCount: entry.pageCount,
    currentPage: entry.displayPage ?? entry.progress.page,
    fileExtension: '.cbz',
    updatedAt: entry.progress.readAt,
  }
}

async function loadHistory() {
  loading.value = true
  error.value = false
  try {
    const [hosted, lan] = await Promise.all([
      fetchMangaLibrary(),
      auth.user?.lan ? Promise.resolve([]) : fetchLANHistory(),
    ])
    const knownFingerprints = new Set(
      hosted.items.map((item) => item.fingerprint).filter((fp): fp is string => Boolean(fp)),
    )
    const remainingLAN = lan.filter((entry) => !knownFingerprints.has(entry.fingerprint))
    library.value = [...hosted.items, ...remainingLAN.map(localHistoryChapter)]
    failedCovers.value.clear()
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

async function removeFromHome(chapter: HistoryChapter) {
  const fingerprint = chapter.lanFingerprint
  if (removing.value.has(chapter.id)) return

  removing.value.add(chapter.id)
  removalError.value = ''
  try {
    await (fingerprint ? hideLANHistory(fingerprint) : hideMangaFromHome(chapter.id))
    library.value = library.value.filter((entry) => entry.id !== chapter.id)
  } catch {
    removalError.value = `Couldn’t remove “${chapter.fileName || chapter.title}” from Home. Try again.`
  } finally {
    removing.value.delete(chapter.id)
  }
}

function pageNumber(chapter: MangaRow) {
  return Math.min(chapter.pageCount, Math.max(1, chapter.currentPage + 1))
}

function progress(chapter: MangaRow) {
  return chapter.pageCount > 0 ? Math.round((pageNumber(chapter) / chapter.pageCount) * 100) : 0
}

function isOffline(chapter: HistoryChapter) {
  return chapter.online === false
}

function isReadable(chapter: HistoryChapter) {
  return !chapter.lanFingerprint && !isOffline(chapter)
}

function readerLink(chapter: MangaRow) {
  return {
    path: '/reader',
    query: { manga: chapter.id, page: pageNumber(chapter) - 1, total: chapter.pageCount },
  }
}

function readDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? 'Recently read' : dateFormatter.format(date)
}

onMounted(loadHistory)
</script>

<template>
  <section class="flex-1 overflow-y-auto p-4 md:p-8 lg:p-12" aria-labelledby="home-title">
    <div class="mx-auto max-w-7xl">
      <header class="mb-8 flex flex-wrap items-end justify-between gap-6">
        <div>
          <p class="mb-3 text-xs font-bold uppercase tracking-[0.2em] text-secondary">
            Your reading history
          </p>
          <h1 id="home-title" class="text-4xl font-bold uppercase tracking-tighter md:text-5xl">
            Latest read chapters
          </h1>
          <p class="mt-3 text-sm text-on-surface-variant">Pick up where you left off.</p>
        </div>
        <RouterLink
          to="/library"
          class="btn-secondary group px-5 py-3 text-xs font-bold uppercase tracking-wider"
        >
          Browse library
          <ArrowRight
            class="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
            aria-hidden="true"
          />
        </RouterLink>
      </header>

      <p v-if="removalError" role="alert" class="mb-6 text-sm text-error">{{ removalError }}</p>

      <div
        v-if="loading"
        role="status"
        class="bg-surface-container-low p-8 text-sm text-on-surface-variant"
      >
        Loading reading history…
      </div>

      <div v-else-if="error" role="alert" class="bg-surface-container-low p-8">
        <h2 class="text-lg font-bold uppercase">Reading history is unavailable</h2>
        <p class="mt-2 text-sm text-on-surface-variant">
          We couldn’t load your latest chapters. Please try again.
        </p>
        <button
          type="button"
          class="btn-primary mt-6 px-5 py-3 text-xs font-bold uppercase tracking-wider"
          @click="loadHistory"
        >
          <RefreshCw class="h-4 w-4" aria-hidden="true" /> Try again
        </button>
      </div>

      <div v-else-if="!latest" class="bg-surface-container-low px-6 py-16 text-center md:py-24">
        <BookOpen class="mx-auto mb-6 h-12 w-12 text-primary-container" aria-hidden="true" />
        <h2 class="text-2xl font-bold uppercase tracking-tight">Your next chapter starts here</h2>
        <p class="mx-auto mt-3 max-w-md text-sm leading-relaxed text-on-surface-variant">
          Open a chapter from your library. The chapters you read will appear here, with your place
          saved.
        </p>
        <RouterLink
          to="/library"
          class="btn-primary group mt-8 px-6 py-4 text-sm font-bold uppercase tracking-wider"
        >
          Open library
          <ArrowRight
            class="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
            aria-hidden="true"
          />
        </RouterLink>
      </div>

      <template v-else>
        <article
          :key="latest.lanFingerprint ?? latest.id"
          class="group relative mb-12 grid border border-outline-variant/25 bg-surface-container-low transition-[background-color,border-color] duration-150 sm:grid-cols-[minmax(0,1fr)_2fr] lg:grid-cols-[minmax(0,1fr)_3fr]"
          :class="
            isOffline(latest)
              ? 'opacity-85'
              : 'hover:border-outline-variant/60 hover:bg-surface-container-high'
          "
        >
          <div
            class="relative flex aspect-3/4 max-h-80 items-center justify-center overflow-hidden bg-surface-container-lowest sm:max-h-none"
          >
            <BookOpen class="absolute h-12 w-12 text-outline" aria-hidden="true" />
            <img
              v-if="!latest.lanFingerprint && !failedCovers.has(latest.id)"
              :src="getMangaCoverUrl(latest.id)"
              alt=""
              class="relative h-full w-full object-cover transition-opacity"
              :class="isOffline(latest) ? 'opacity-50 grayscale' : ''"
              decoding="async"
              @error="failedCovers.add(latest.id)"
            />
            <span
              v-if="isOffline(latest)"
              class="absolute bottom-3 left-3 inline-flex items-center gap-1.5 border border-outline-variant/40 bg-surface-container-lowest/90 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-on-surface-variant backdrop-blur-sm"
            >
              <span class="h-2 w-2 shrink-0 bg-outline" aria-hidden="true" />
              Offline · {{ latest.deviceName || 'Device' }}
            </span>
            <span
              v-else-if="latest.id < 0 && latest.deviceName"
              class="absolute bottom-3 left-3 inline-flex items-center gap-1.5 border border-outline-variant/35 bg-surface-container-lowest/90 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-on-surface backdrop-blur-sm"
            >
              <span
                class="h-2 w-2 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
                aria-hidden="true"
              />
              {{ latest.deviceName }}
            </span>
          </div>
          <div class="flex min-w-0 flex-col items-start justify-between gap-8 p-6 md:p-8 lg:p-10">
            <div class="w-full">
              <p
                class="mb-5 flex items-center gap-2 text-xs font-bold uppercase tracking-widest text-secondary"
              >
                <History class="h-4 w-4" aria-hidden="true" /> Last read
              </p>
              <h2
                :title="latest.fileName || latest.title"
                class="break-words text-2xl font-bold uppercase leading-tight tracking-tighter md:text-4xl"
                :class="isOffline(latest) ? 'text-on-surface-variant' : 'group-hover:text-primary'"
              >
                {{ mangaTitle(latest) }}
              </h2>
              <p v-if="mangaSubtitle(latest)" class="mt-3 text-sm text-on-surface-variant">
                {{ mangaSubtitle(latest) }}
              </p>
              <p v-if="latest.lanFingerprint" class="mt-3 text-sm text-secondary">On your PC</p>
              <p
                v-else-if="isOffline(latest)"
                class="mt-3 flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-on-surface-variant"
              >
                <WifiOff class="h-3.5 w-3.5 text-secondary" aria-hidden="true" />
                {{ latest.deviceName || 'Device' }} is offline
              </p>
              <time
                :datetime="latest.updatedAt"
                class="mt-4 block text-xs text-on-surface-variant"
                >{{ readDate(latest.updatedAt) }}</time
              >
            </div>
            <div class="w-full">
              <div
                class="mb-3 flex flex-wrap justify-between gap-2 text-xs text-on-surface-variant"
              >
                <span>Page {{ pageNumber(latest) }} of {{ latest.pageCount }}</span>
                <span class="font-bold text-secondary">{{
                  pageNumber(latest) === latest.pageCount
                    ? 'Last page reached'
                    : `${progress(latest)}% read`
                }}</span>
              </div>
              <div class="mb-6 h-1 bg-surface-container-highest" aria-hidden="true">
                <div
                  class="h-full bg-primary-container"
                  :style="{ width: `${progress(latest)}%` }"
                ></div>
              </div>
              <div
                class="flex flex-wrap items-center gap-3"
                :class="{ 'justify-end': latest.lanFingerprint }"
              >
                <RouterLink
                  v-if="isReadable(latest)"
                  :to="readerLink(latest)"
                  class="home-link btn-primary px-6 py-3.5 text-xs font-bold uppercase tracking-wider"
                >
                  Resume reading
                  <ArrowRight
                    class="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
                    aria-hidden="true"
                  />
                </RouterLink>
                <RouterLink
                  v-else-if="isOffline(latest)"
                  to="/settings#pc-library"
                  class="btn-secondary relative z-10 px-5 py-3 text-xs font-bold uppercase tracking-wider"
                >
                  Check devices
                </RouterLink>
                <button
                  type="button"
                  class="btn-icon relative z-10 size-9 shrink-0 hover:text-error"
                  title="Remove from Home"
                  :aria-label="`Remove from Home (${latest.fileName || latest.title})`"
                  :disabled="removing.has(latest.id)"
                  @click="removeFromHome(latest)"
                >
                  <X class="size-4" aria-hidden="true" />
                </button>
              </div>
            </div>
          </div>
        </article>

        <section v-if="earlier.length" aria-labelledby="earlier-title">
          <div class="mb-6 flex flex-wrap items-center justify-between gap-2">
            <h2 id="earlier-title" class="text-xl font-bold uppercase tracking-tight">
              Previously read
            </h2>
            <span class="text-xs text-on-surface-variant"
              >Most recent first · Latest {{ chapters.length }} chapters</span
            >
          </div>
          <div class="grid grid-cols-2 gap-3 md:grid-cols-3 md:gap-6 xl:grid-cols-4">
            <article
              v-for="chapter in earlier"
              :key="chapter.lanFingerprint ?? chapter.id"
              class="group relative flex min-w-0 flex-col border border-outline-variant/25 bg-surface-container-low transition-[background-color,border-color,opacity] duration-150"
              :class="
                isOffline(chapter)
                  ? 'opacity-70'
                  : 'hover:border-outline-variant/60 hover:bg-surface-container-high'
              "
            >
              <div
                class="relative flex aspect-3/4 items-center justify-center overflow-hidden bg-surface-container-lowest"
              >
                <BookOpen class="absolute h-10 w-10 text-outline" aria-hidden="true" />
                <img
                  v-if="!chapter.lanFingerprint && !failedCovers.has(chapter.id)"
                  :src="getMangaCoverUrl(chapter.id)"
                  alt=""
                  class="relative h-full w-full object-cover"
                  :class="isOffline(chapter) ? 'opacity-50 grayscale' : ''"
                  loading="lazy"
                  decoding="async"
                  @error="failedCovers.add(chapter.id)"
                />
                <span
                  v-if="pageNumber(chapter) === chapter.pageCount"
                  class="absolute right-2 top-2 bg-secondary-container px-2 py-1 text-[10px] font-bold uppercase text-on-secondary-container"
                  >Last page reached</span
                >
                <span
                  v-if="isOffline(chapter)"
                  class="absolute bottom-2 left-2 inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 border border-outline-variant/40 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface-variant backdrop-blur-sm"
                >
                  <span class="h-1.5 w-1.5 shrink-0 bg-outline" aria-hidden="true" />
                  <span class="truncate">Offline · {{ chapter.deviceName || 'Device' }}</span>
                </span>
                <span
                  v-else-if="chapter.id < 0 && chapter.deviceName"
                  class="absolute bottom-2 left-2 inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 border border-outline-variant/35 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface backdrop-blur-sm"
                >
                  <span
                    class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
                    aria-hidden="true"
                  />
                  <span class="truncate">{{ chapter.deviceName }}</span>
                </span>
              </div>
              <div class="flex flex-1 flex-col gap-3 p-3 md:p-5">
                <h3
                  :title="chapter.fileName || chapter.title"
                  class="break-words text-sm font-bold uppercase leading-snug tracking-tight md:text-base"
                  :class="isOffline(chapter) ? 'text-on-surface-variant' : 'group-hover:text-primary'"
                >
                  <template v-if="!isReadable(chapter)">{{ mangaTitle(chapter) }}</template>
                  <RouterLink v-else :to="readerLink(chapter)" class="home-link">
                    {{ mangaTitle(chapter) }}
                  </RouterLink>
                </h3>
                <p v-if="mangaSubtitle(chapter)" class="text-xs text-on-surface-variant">
                  {{ mangaSubtitle(chapter) }}
                </p>
                <time :datetime="chapter.updatedAt" class="text-xs text-on-surface-variant">{{
                  readDate(chapter.updatedAt)
                }}</time>
                <p v-if="chapter.lanFingerprint" class="text-xs text-secondary">On your PC</p>
                <div class="mt-auto pt-2">
                  <div class="mb-3 h-1 bg-surface-container-highest" aria-hidden="true">
                    <div
                      class="h-full bg-primary-container"
                      :style="{ width: `${progress(chapter)}%` }"
                    ></div>
                  </div>
                  <div
                    class="flex items-center justify-between gap-2 text-xs text-on-surface-variant"
                  >
                    <span>Page {{ pageNumber(chapter) }} / {{ chapter.pageCount }}</span>
                    <button
                      type="button"
                      class="btn-icon relative z-10 size-8 shrink-0 hover:text-error"
                      title="Remove from Home"
                      :aria-label="`Remove from Home (${chapter.fileName || chapter.title})`"
                      :disabled="removing.has(chapter.id)"
                      @click="removeFromHome(chapter)"
                    >
                      <X class="size-4" aria-hidden="true" />
                    </button>
                  </div>
                </div>
              </div>
            </article>
          </div>
        </section>
      </template>
    </div>
  </section>
</template>

<style scoped>
.home-link::after {
  position: absolute;
  inset: 0;
  content: '';
}

.home-link:focus-visible::after {
  outline: 2px solid var(--color-primary);
  outline-offset: 4px;
}
</style>
