<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ArrowRight, BookOpen, RefreshCw, WifiOff, X } from 'lucide-vue-next'
import { RouterLink } from 'vue-router'
import { fetchMangaLibrary, getMangaCoverUrl, hideMangaFromHome } from '../api/manga'
import { fetchLANHistory, hideLANHistory, type LANReadingHistory } from '../api/lan'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { useUploadStore } from '../stores/upload'
import DeviceUploadButton from '../components/ui/DeviceUploadButton.vue'
import FormatStamp from '../components/ui/FormatStamp.vue'
import { getMediaFormat, type MangaRow } from '../types/api'
import { mangaTitle, mangaSubtitle } from '../utils/mangaMetadata'

type HistoryChapter = MangaRow & { lanFingerprint?: string }

const auth = useAuthStore()
const deviceStore = useDeviceStore()
const uploadStore = useUploadStore()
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

const SEGMENTS = 12
const dateFormatter = new Intl.DateTimeFormat(undefined, {
  dateStyle: 'medium',
  timeStyle: 'short',
})

function localHistoryChapter(entry: LANReadingHistory, index: number): HistoryChapter {
  const dotIdx = entry.filename.lastIndexOf('.')
  const ext = dotIdx >= 0 ? entry.filename.slice(dotIdx) : '.cbz'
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
    location: entry.progress.location,
    fileExtension: ext,
    format: entry.format,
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
  if (getMediaFormat(chapter) === 'epub') {
    return Math.min(100, Math.max(0, chapter.currentPage))
  }
  return chapter.pageCount > 0 ? Math.round((pageNumber(chapter) / chapter.pageCount) * 100) : 0
}

function progressText(chapter: MangaRow) {
  if (getMediaFormat(chapter) === 'epub') {
    return `${progress(chapter)}%`
  }
  return `P.${pageNumber(chapter)} / ${chapter.pageCount}`
}

function isCompleted(chapter: MangaRow) {
  if (getMediaFormat(chapter) === 'epub') return chapter.currentPage >= 100
  return pageNumber(chapter) === chapter.pageCount
}

function filledSegments(chapter: MangaRow) {
  return Math.max(1, Math.round((progress(chapter) / 100) * SEGMENTS))
}

function isOffline(chapter: HistoryChapter) {
  return chapter.online === false
}

function isReadable(chapter: HistoryChapter) {
  return !chapter.lanFingerprint && !isOffline(chapter)
}

function isUploadableDeviceChapter(chapter: HistoryChapter) {
  return !auth.user?.lan && chapter.id < 0 && !chapter.lanFingerprint && !isOffline(chapter)
}

watch(
  () => deviceStore.catalogVersion,
  (version) => {
    if (version > 0 && !auth.user?.lan) void loadHistory()
  },
)

function readerLink(chapter: MangaRow) {
  return {
    path: '/reader',
    query: {
      manga: chapter.id,
      page: getMediaFormat(chapter) === 'epub' ? chapter.currentPage || 0 : pageNumber(chapter) - 1,
      total: chapter.pageCount,
      format: getMediaFormat(chapter),
    },
  }
}

function readDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? 'Recently read' : dateFormatter.format(date)
}

onMounted(loadHistory)
</script>

<template>
  <section class="flex-1 overflow-y-auto px-4 py-6 md:px-8 md:py-8" aria-labelledby="home-title">
    <div class="mx-auto max-w-6xl">
      <header class="mb-7 flex items-end justify-between gap-4 border-b-2 border-line-strong pb-4">
        <div class="min-w-0">
          <p class="section-stamp mb-1">Reading Deck</p>
          <h1
            id="home-title"
            class="font-display text-2xl font-bold uppercase tracking-tight leading-none text-fg md:text-3xl"
          >
            Continue reading
          </h1>
        </div>

        <RouterLink to="/library" class="btn-secondary shrink-0">
          <span class="hidden sm:inline">Browse library</span>
          <span class="sm:hidden">Library</span>
          <ArrowRight class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </RouterLink>
      </header>

      <div
        v-if="removalError"
        role="alert"
        class="mb-5 rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
      >
        {{ removalError }}
      </div>

      <div
        v-if="loading"
        role="status"
        class="press-card p-8 font-mono text-xs uppercase tracking-wider text-fg-muted"
      >
        Loading reading history…
      </div>

      <div v-else-if="error" role="alert" class="press-frame p-8">
        <p class="section-stamp text-danger">Error // Offline</p>
        <h2 class="mt-1 font-display text-lg font-bold uppercase text-fg">
          Reading history is unavailable
        </h2>
        <p class="mt-1 text-sm text-fg-muted">
          We couldn’t load your recent chapters. Please try again.
        </p>
        <button type="button" class="btn-primary mt-5" @click="loadHistory">
          <RefreshCw class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
          <span>Try again</span>
        </button>
      </div>

      <div v-else-if="!latest" class="press-frame px-6 py-16 text-center md:py-20">
        <div
          class="mx-auto mb-4 flex h-11 w-11 items-center justify-center rounded-[2px] border border-line-strong bg-elevated text-accent"
        >
          <BookOpen class="h-5 w-5" :stroke-width="2" aria-hidden="true" />
        </div>
        <h2 class="font-display text-lg font-bold uppercase tracking-tight text-fg">
          Your next chapter starts here
        </h2>
        <p class="mx-auto mt-1.5 max-w-sm text-sm text-fg-muted">
          Open a chapter from your library and your reading progress will appear here automatically.
        </p>
        <RouterLink to="/library" class="btn-primary mt-6">
          <span>Open library</span>
          <ArrowRight class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        </RouterLink>
      </div>

      <template v-else>
        <!-- Hero Continue Reading Module -->
        <article
          :key="latest.lanFingerprint ?? latest.id"
          class="press-frame group relative mb-10 flex flex-col overflow-hidden sm:flex-row"
          :class="isOffline(latest) ? 'opacity-80' : ''"
        >
          <div
            class="relative flex aspect-[16/10] w-full shrink-0 items-center justify-center overflow-hidden border-b border-line-strong bg-elevated sm:aspect-[2/3] sm:w-44 sm:border-b-0 sm:border-r md:w-52"
          >
            <img
              v-if="!latest.lanFingerprint && !failedCovers.has(latest.id)"
              :src="getMangaCoverUrl(latest.id)"
              alt=""
              class="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
              :class="isOffline(latest) ? 'opacity-50 grayscale' : ''"
              decoding="async"
              @error="failedCovers.add(latest.id)"
            />
            <BookOpen v-else class="h-9 w-9 text-fg-subtle" :stroke-width="1.75" aria-hidden="true" />

            <div class="pointer-events-none absolute left-2 top-2 flex items-center gap-1">
              <span
                class="rounded-[2px] bg-accent px-1.5 py-0.5 font-mono text-[10px] font-bold uppercase leading-none tracking-wider text-accent-fg"
              >
                ACTIVE
              </span>
              <FormatStamp :format="getMediaFormat(latest)" size="sm" />
            </div>
          </div>

          <div class="flex min-w-0 flex-1 flex-col justify-between gap-5 p-5 md:p-6">
            <div>
              <div class="flex items-start justify-between gap-3">
                <div class="flex flex-wrap items-center gap-2 font-mono text-[11px] uppercase tracking-wider text-fg-muted">
                  <time :datetime="latest.updatedAt">{{ readDate(latest.updatedAt) }}</time>

                  <span
                    v-if="isOffline(latest)"
                    class="inline-flex items-center gap-1.5 rounded-[2px] border border-line-strong bg-elevated px-2 py-0.5 text-[10px] font-bold text-fg-muted"
                  >
                    <WifiOff class="h-3 w-3" :stroke-width="2" aria-hidden="true" />
                    OFFLINE · {{ latest.deviceName || 'Device' }}
                  </span>
                  <span
                    v-else-if="latest.id < 0 && latest.deviceName"
                    class="inline-flex items-center gap-1.5 rounded-[2px] border border-line-strong bg-elevated px-2 py-0.5 text-[10px] font-bold text-fg"
                  >
                    <span class="h-1.5 w-1.5 rounded-full led-online" aria-hidden="true" />
                    {{ latest.deviceName }}
                  </span>
                  <span
                    v-else-if="latest.lanFingerprint"
                    class="rounded-[2px] border border-line-strong bg-elevated px-2 py-0.5 text-[10px] font-bold text-fg-muted"
                  >
                    ON PC
                  </span>
                </div>

                <button
                  type="button"
                  class="btn-icon relative z-10 h-8 w-8 shrink-0 hover:text-danger"
                  title="Remove from Home"
                  :aria-label="`Remove from Home (${latest.fileName || latest.title})`"
                  :disabled="removing.has(latest.id)"
                  @click="removeFromHome(latest)"
                >
                  <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
                </button>
              </div>

              <h2
                :title="latest.fileName || latest.title"
                class="mt-2.5 break-words font-display text-2xl font-bold uppercase tracking-tight leading-tight text-fg md:text-3xl"
              >
                {{ mangaTitle(latest) }}
              </h2>
              <p v-if="mangaSubtitle(latest)" class="mt-1 font-mono text-xs text-fg-muted">
                {{ mangaSubtitle(latest) }}
              </p>
            </div>

            <div class="space-y-4">
              <!-- Mechanical 12-segment progress gauge -->
              <div>
                <div class="mb-2 flex items-center justify-between gap-2 font-mono text-xs font-bold uppercase tabular-nums">
                  <span class="text-fg-muted">
                    {{ progressText(latest) }}
                  </span>
                  <span class="text-accent">
                    {{ isCompleted(latest) ? 'COMPLETED' : `${progress(latest)}%` }}
                  </span>
                </div>
                <div class="grid grid-cols-12 gap-1" aria-hidden="true">
                  <div
                    v-for="seg in SEGMENTS"
                    :key="seg"
                    class="h-2 rounded-[1px] transition-colors"
                    :class="seg <= filledSegments(latest) ? 'bg-accent' : 'bg-subtle'"
                  />
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-2.5">
                <RouterLink v-if="isReadable(latest)" :to="readerLink(latest)" class="home-link btn-primary">
                  <span>Resume reading</span>
                  <ArrowRight class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
                </RouterLink>
                <RouterLink
                  v-else-if="isOffline(latest)"
                  to="/settings#pc-library"
                  class="btn-secondary relative z-10"
                >
                  Check devices
                </RouterLink>
                <DeviceUploadButton
                  v-if="isUploadableDeviceChapter(latest)"
                  class="relative z-10"
                  variant="secondary"
                  :manga-id="latest.id"
                  :fingerprint="latest.fingerprint"
                  :folder-id="latest.folderId"
                  :title="mangaTitle(latest)"
                  @open-transfers="uploadStore.openPanel()"
                  @error="removalError = $event"
                />
              </div>
            </div>
          </div>
        </article>

        <!-- Previously Read Grid -->
        <section v-if="earlier.length" aria-labelledby="earlier-title">
          <div class="mb-4 flex items-baseline justify-between gap-2 border-b border-line pb-2">
            <h2 id="earlier-title" class="section-stamp text-fg">Recent Archive</h2>
            <span class="font-mono text-[11px] font-semibold text-fg-subtle tabular-nums">
              {{ String(chapters.length).padStart(2, '0') }} CHAPTERS
            </span>
          </div>

          <div class="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
            <article
              v-for="(chapter, idx) in earlier"
              :key="chapter.lanFingerprint ?? chapter.id"
              class="press-card-interactive group relative flex min-w-0 flex-col p-2"
              :class="isOffline(chapter) ? 'opacity-65' : ''"
            >
              <div class="relative aspect-[2/3] w-full overflow-hidden rounded-[1px] border border-line bg-elevated">
                <img
                  v-if="!chapter.lanFingerprint && !failedCovers.has(chapter.id)"
                  :src="getMangaCoverUrl(chapter.id)"
                  alt=""
                  class="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
                  :class="isOffline(chapter) ? 'opacity-50 grayscale' : ''"
                  loading="lazy"
                  decoding="async"
                  @error="failedCovers.add(chapter.id)"
                />
                <div v-else class="flex h-full w-full items-center justify-center bg-elevated">
                  <BookOpen class="h-7 w-7 text-fg-subtle" :stroke-width="1.75" aria-hidden="true" />
                </div>

                <!-- Index & format stamp -->
                <div class="pointer-events-none absolute left-1.5 top-1.5 flex items-center gap-1">
                  <span
                    class="rounded-[1px] bg-black/80 px-1.5 py-0.5 font-mono text-[10px] font-bold leading-none text-white tabular-nums"
                  >
                    {{ String(idx + 2).padStart(2, '0') }}
                  </span>
                  <FormatStamp :format="getMediaFormat(chapter)" />
                </div>

                <!-- Action buttons -->
                <div class="absolute right-1.5 top-1.5 z-10 flex items-center gap-1">
                  <DeviceUploadButton
                    v-if="isUploadableDeviceChapter(chapter)"
                    variant="icon"
                    :manga-id="chapter.id"
                    :fingerprint="chapter.fingerprint"
                    :folder-id="chapter.folderId"
                    :title="mangaTitle(chapter)"
                    @open-transfers="uploadStore.openPanel()"
                    @error="removalError = $event"
                  />
                  <button
                    type="button"
                    class="focus-ring flex h-7 w-7 items-center justify-center rounded-[2px] border border-line-strong bg-surface/95 text-fg-muted transition-opacity hover:border-danger hover:text-danger md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100"
                    title="Remove from Home"
                    :aria-label="`Remove from Home (${chapter.fileName || chapter.title})`"
                    :disabled="removing.has(chapter.id)"
                    @click="removeFromHome(chapter)"
                  >
                    <X class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
                  </button>
                </div>

                <!-- Bottom badges -->
                <span
                  v-if="isOffline(chapter)"
                  class="absolute bottom-2 left-1.5 max-w-[calc(100%-0.75rem)] truncate rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white/85"
                >
                  OFFLINE · {{ chapter.deviceName || 'Device' }}
                </span>
                <span
                  v-else-if="chapter.id < 0 && chapter.deviceName"
                  class="absolute bottom-2 left-1.5 inline-flex max-w-[calc(100%-0.75rem)] items-center gap-1 rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white"
                >
                  <span class="h-1.5 w-1.5 shrink-0 rounded-full led-online" aria-hidden="true" />
                  <span class="truncate">{{ chapter.deviceName }}</span>
                </span>
                <span
                  v-else-if="isCompleted(chapter)"
                  class="absolute bottom-2 left-1.5 rounded-[1px] bg-accent px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-accent-fg"
                >
                  DONE
                </span>

                <div class="absolute inset-x-0 bottom-0 h-[3px] bg-black/50" aria-hidden="true">
                  <div class="h-full bg-accent" :style="{ width: `${progress(chapter)}%` }" />
                </div>
              </div>

              <div class="mt-2.5 min-w-0 space-y-0.5 px-0.5">
                <h3
                  :title="chapter.fileName || chapter.title"
                  class="line-clamp-2 font-display text-xs font-bold uppercase leading-snug tracking-tight text-fg transition-colors"
                  :class="isOffline(chapter) ? 'text-fg-muted' : 'group-hover:text-accent'"
                >
                  <template v-if="!isReadable(chapter)">{{ mangaTitle(chapter) }}</template>
                  <RouterLink v-else :to="readerLink(chapter)" class="home-link">
                    {{ mangaTitle(chapter) }}
                  </RouterLink>
                </h3>
                <p v-if="mangaSubtitle(chapter)" class="truncate font-mono text-[10px] text-fg-muted">
                  {{ mangaSubtitle(chapter) }}
                </p>
                <div class="flex items-center justify-between gap-2 pt-1 font-mono text-[10px] font-semibold text-fg-subtle tabular-nums">
                  <span>{{ progressText(chapter) }}</span>
                  <span class="text-accent">{{ progress(chapter) }}%</span>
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
  outline: 2px solid var(--accent);
  outline-offset: 2px;
  border-radius: 2px;
}
</style>
