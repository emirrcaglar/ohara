<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { BookOpen, FileText, Info, WifiOff } from 'lucide-vue-next'
import type { MangaRow } from '../types/api'
import { getMediaFormat } from '../types/api'
import { mangaTitle, mangaSubtitle } from '../utils/mangaMetadata'
import ActionMenu, { type ActionMenuAnchor, type ActionMenuItem } from './ui/ActionMenu.vue'
import DeviceUploadButton from './ui/DeviceUploadButton.vue'
import FormatStamp from './ui/FormatStamp.vue'

const props = defineProps<{
  manga: MangaRow
  coverUrl?: string
  stats?: string
  category?: string
  readOnly?: boolean
  canUploadToServer?: boolean
  index?: number
}>()

const emit = defineEmits<{
  click: [item: MangaRow]
  move: [item: MangaRow]
  delete: [item: MangaRow, anchor: ActionMenuAnchor]
  openTransfers: []
  uploadError: [message: string]
}>()

const menuOpen = ref(false)
const showDetails = ref(false)
const coverFailed = ref(false)

watch(
  () => props.coverUrl,
  () => {
    coverFailed.value = false
  },
)

const isOffline = computed(() => props.manga.online === false)
const isDeviceOnly = computed(() => props.manga.id < 0)
const format = computed(() => getMediaFormat(props.manga))

const progressPercent = computed(() => {
  if (!props.manga.pageCount || props.manga.currentPage <= 0) return 0
  if (format.value === 'epub') {
    return Math.min(100, Math.max(1, props.manga.currentPage))
  }
  return Math.min(100, Math.round(((props.manga.currentPage + 1) / props.manga.pageCount) * 100))
})

const progressLabel = computed(() => {
  if (format.value === 'epub') {
    if (props.manga.currentPage >= 100) return 'DONE'
    if (props.manga.currentPage > 0) return `${props.manga.currentPage}%`
    return 'BOOK'
  }
  return props.manga.currentPage > 0
    ? `P.${props.manga.currentPage + 1}/${props.manga.pageCount}P`
    : `${props.manga.pageCount}P`
})

const sourceSummary = computed(() => {
  if (!props.manga.sources?.length) return ''
  return props.manga.sources
    .map((source) => {
      if (source.type === 'server') return 'Server'
      const label = source.deviceName || 'Device'
      return `${label} (${source.online ? 'Online' : 'Offline'})`
    })
    .join(', ')
})

const hasReleaseDetails = computed(() => Boolean(props.manga?.metadata || sourceSummary.value))

const menuItems: ActionMenuItem[] = [
  { id: 'move', label: 'Move', icon: 'drive_file_move' },
  { id: 'delete', label: 'Delete', icon: 'delete', danger: true },
]

function handleClick() {
  if (menuOpen.value) return
  emit('click', props.manga)
}

function handleMenuSelect(action: string, anchor: ActionMenuAnchor) {
  if (action === 'move') emit('move', props.manga)
  else if (action === 'delete') emit('delete', props.manga, anchor)
}
</script>

<template>
  <article
    class="press-card-interactive group relative flex flex-col p-2"
    :class="[menuOpen || showDetails ? 'z-20' : '', isOffline ? 'opacity-65' : '']"
  >
    <div
      class="relative aspect-[2/3] w-full overflow-hidden rounded-[1px] border border-line bg-elevated"
      :class="isOffline ? 'cursor-not-allowed' : 'cursor-pointer'"
      @click="handleClick"
    >
      <img
        v-if="coverUrl && !coverFailed"
        :src="coverUrl"
        alt=""
        class="h-full w-full object-cover transition-transform duration-300"
        :class="isOffline ? 'opacity-45 grayscale' : 'group-hover:scale-[1.03]'"
        loading="lazy"
        decoding="async"
        @error="coverFailed = true"
      />
      <div
        v-else-if="format !== 'cbz' && !isOffline"
        class="flex h-full w-full flex-col justify-between bg-surface p-3 text-left"
        style="
          background-image: linear-gradient(to bottom, transparent 96%, var(--border) 96%);
          background-size: 100% 18px;
        "
      >
        <div class="flex items-center justify-between border-b border-line-strong pb-1.5">
          <FileText
            v-if="format === 'pdf'"
            class="h-3.5 w-3.5 text-fg-muted"
            :stroke-width="2"
            aria-hidden="true"
          />
          <BookOpen v-else class="h-3.5 w-3.5 text-accent" :stroke-width="2" aria-hidden="true" />
          <span class="font-mono text-[8px] font-bold uppercase tracking-[0.16em] text-fg-subtle">
            OHARA PRESS
          </span>
        </div>
        <p class="my-auto line-clamp-4 font-display text-xs font-bold uppercase leading-snug tracking-tight text-fg">
          {{ mangaTitle(manga) }}
        </p>
        <div class="border-t border-line pt-1 font-mono text-[9px] font-bold uppercase tracking-wider text-fg-subtle">
          {{ format === 'pdf' ? `${manga.pageCount}P DOC` : 'EPUB' }}
        </div>
      </div>
      <div
        v-else
        class="flex h-full w-full flex-col items-center justify-center gap-2 px-3 text-center text-fg-subtle"
      >
        <WifiOff v-if="isOffline" class="h-6 w-6" :stroke-width="1.75" aria-hidden="true" />
        <BookOpen v-else class="h-6 w-6" :stroke-width="1.75" aria-hidden="true" />
        <span class="font-mono text-[10px] uppercase tracking-wider">
          {{ isOffline ? 'OFFLINE' : 'NO COVER' }}
        </span>
      </div>

      <div class="pointer-events-none absolute left-1.5 top-1.5 flex items-center gap-1">
        <span
          v-if="typeof index === 'number'"
          class="rounded-[1px] bg-black/80 px-1.5 py-0.5 font-mono text-[10px] font-bold leading-none text-white tabular-nums"
        >
          {{ String(index + 1).padStart(2, '0') }}
        </span>
        <FormatStamp :format="format" />
      </div>

      <span
        v-if="isOffline"
        class="pointer-events-none absolute bottom-2 left-1.5 max-w-[calc(100%-0.75rem)] truncate rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white/85"
      >
        OFFLINE · {{ manga.deviceName || 'Device' }}
      </span>
      <span
        v-else-if="isDeviceOnly && manga.deviceName"
        class="pointer-events-none absolute bottom-2 left-1.5 inline-flex max-w-[calc(100%-0.75rem)] items-center gap-1 rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white"
      >
        <span class="h-1.5 w-1.5 shrink-0 rounded-full led-online" aria-hidden="true" />
        <span class="truncate">{{ manga.deviceName }}</span>
      </span>

      <div
        v-if="progressPercent > 0"
        class="pointer-events-none absolute inset-x-0 bottom-0 h-[3px] bg-black/55"
        aria-hidden="true"
      >
        <div class="h-full bg-accent" :style="{ width: `${progressPercent}%` }" />
      </div>
    </div>

    <div
      v-if="!readOnly"
      class="absolute right-3.5 top-3.5 transition-opacity md:opacity-0 md:group-hover:opacity-100"
      :class="menuOpen ? 'md:opacity-100' : ''"
    >
      <ActionMenu
        :label="`Actions for ${mangaTitle(manga)}`"
        :items="menuItems"
        @select="handleMenuSelect"
        @open-change="menuOpen = $event"
      />
    </div>

    <div class="mt-2.5 flex min-w-0 flex-1 flex-col space-y-0.5 px-0.5">
      <button
        type="button"
        class="focus-ring block w-full text-left"
        :class="isOffline ? 'cursor-not-allowed' : ''"
        @click="handleClick"
      >
        <h3
          :title="manga.fileName || manga.title"
          class="line-clamp-2 font-display text-xs font-bold uppercase leading-snug tracking-tight transition-colors"
          :class="isOffline ? 'text-fg-muted' : 'text-fg group-hover:text-accent'"
        >
          {{ mangaTitle(manga) }}
        </h3>
      </button>

      <p v-if="mangaSubtitle(manga)" class="truncate font-mono text-[10px] text-fg-muted">
        {{ mangaSubtitle(manga) }}
      </p>

      <div class="mt-auto flex items-center justify-between gap-1.5 pt-1.5">
        <span class="min-w-0 truncate font-mono text-[10px] font-semibold text-fg-subtle tabular-nums">
          {{ progressLabel }}
        </span>

        <div class="flex shrink-0 items-center gap-1">
          <DeviceUploadButton
            v-if="canUploadToServer"
            :manga-id="manga.id"
            :fingerprint="manga.fingerprint"
            :folder-id="manga.folderId"
            :offline="isOffline"
            :title="mangaTitle(manga)"
            @open-transfers="emit('openTransfers')"
            @error="emit('uploadError', $event)"
          />

          <button
            v-if="hasReleaseDetails"
            type="button"
            class="btn-icon h-6 w-6"
            :aria-expanded="showDetails"
            aria-label="Release details"
            title="Release details"
            @click.stop="showDetails = !showDetails"
          >
            <Info class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
          </button>
        </div>
      </div>

      <dl
        v-if="showDetails && hasReleaseDetails"
        class="mt-2 space-y-1.5 rounded-[2px] border border-line-strong bg-elevated p-2.5 text-[11px] text-fg-muted"
        @click.stop
      >
        <div>
          <dt class="section-stamp text-[9px]">Format</dt>
          <dd class="mt-0.5"><FormatStamp :format="format" /></dd>
        </div>
        <div>
          <dt class="section-stamp text-[9px]">File</dt>
          <dd class="break-all font-mono text-[10px] text-fg">{{ manga.fileName || manga.title }}</dd>
        </div>
        <div v-if="sourceSummary">
          <dt class="section-stamp text-[9px]">Available on</dt>
          <dd class="text-fg">{{ sourceSummary }}</dd>
        </div>
        <div v-if="manga.metadata?.group">
          <dt class="section-stamp text-[9px]">Group</dt>
          <dd class="text-fg">{{ manga.metadata.group }}</dd>
        </div>
        <div v-if="manga.metadata?.language">
          <dt class="section-stamp text-[9px]">Language</dt>
          <dd class="text-fg">{{ manga.metadata.language }}</dd>
        </div>
      </dl>
    </div>
  </article>
</template>
