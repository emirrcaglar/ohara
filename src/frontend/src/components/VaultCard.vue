<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { MangaRow } from '../types/api'
import { mangaTitle, mangaSubtitle } from '../utils/mangaMetadata'
import ActionMenu, { type ActionMenuAnchor, type ActionMenuItem } from './ui/ActionMenu.vue'

const props = defineProps<{
  manga: MangaRow
  coverUrl?: string
  stats?: string
  category?: string
  readOnly?: boolean
}>()

const emit = defineEmits<{
  click: [item: MangaRow]
  move: [item: MangaRow]
  delete: [item: MangaRow, anchor: ActionMenuAnchor]
}>()

const menuOpen = ref(false)
const coverFailed = ref(false)

watch(
  () => props.coverUrl,
  () => {
    coverFailed.value = false
  },
)

const isOffline = computed(() => props.manga.online === false)
const isDeviceOnly = computed(() => props.manga.id < 0)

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
    class="group relative flex h-full flex-col border border-outline-variant/25 bg-surface-container-low transition-[background-color,border-color,opacity] duration-150"
    :class="[
      menuOpen ? 'z-20' : '',
      isOffline
        ? 'cursor-not-allowed opacity-70 hover:border-outline-variant/45'
        : 'cursor-pointer hover:border-outline-variant/60 hover:bg-surface-container-high',
    ]"
    @click="handleClick"
  >
    <div
      class="relative flex aspect-3/4 items-center justify-center overflow-hidden bg-surface-container-lowest"
    >
      <img
        v-if="coverUrl && !coverFailed"
        :src="coverUrl"
        alt=""
        class="h-full w-full object-cover grayscale transition-[filter,opacity,transform] duration-200"
        :class="
          isOffline
            ? 'opacity-45'
            : 'opacity-80 group-hover:scale-[1.02] group-hover:opacity-100 group-hover:grayscale-0'
        "
        loading="lazy"
        decoding="async"
        @error="coverFailed = true"
      />
      <div
        v-else
        class="flex flex-col items-center gap-2 px-3 text-center text-on-surface-variant"
      >
        <span class="material-symbols-outlined text-2xl opacity-45" aria-hidden="true">
          {{ isOffline ? 'cloud_off' : 'menu_book' }}
        </span>
        <span class="font-mono text-[9px] uppercase tracking-wider opacity-75">
          {{ isOffline ? 'Device offline' : 'No cover' }}
        </span>
      </div>

      <span
        class="pointer-events-none absolute left-2 top-2 bg-secondary-container px-2 py-0.5 text-[9px] font-black uppercase tracking-wider text-on-secondary-container"
        >{{ manga.fileExtension }}</span
      >

      <span
        v-if="isOffline"
        class="pointer-events-none absolute bottom-2 left-2 inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 border border-outline-variant/40 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface-variant backdrop-blur-sm"
      >
        <span class="h-1.5 w-1.5 shrink-0 bg-outline" aria-hidden="true" />
        <span class="truncate">Offline · {{ manga.deviceName || 'Device' }}</span>
      </span>
      <span
        v-else-if="isDeviceOnly && manga.deviceName"
        class="pointer-events-none absolute bottom-2 left-2 inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 border border-outline-variant/35 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface backdrop-blur-sm"
      >
        <span
          class="h-1.5 w-1.5 shrink-0 bg-primary-container shadow-[0_0_6px_var(--color-primary-container)]"
          aria-hidden="true"
        />
        <span class="truncate">{{ manga.deviceName }}</span>
      </span>
    </div>

    <div v-if="!readOnly" class="absolute right-2 top-2">
      <ActionMenu
        :label="`Actions for ${mangaTitle(manga)}`"
        :items="menuItems"
        @select="handleMenuSelect"
        @open-change="menuOpen = $event"
      />
    </div>

    <div class="relative flex flex-1 flex-col p-2.5 md:p-4">
      <p class="mb-1 hidden text-[9px] font-bold uppercase tracking-widest text-secondary md:block">
        {{ category }}
      </p>
      <h3
        :title="manga.fileName || manga.title"
        class="mb-1 overflow-hidden text-xs font-bold uppercase leading-tight tracking-tight transition-colors wrap-anywhere md:mb-2 md:text-lg"
        :class="isOffline ? 'text-on-surface-variant' : 'group-hover:text-primary'"
      >
        {{ mangaTitle(manga) }}
      </h3>
      <p
        v-if="mangaSubtitle(manga)"
        class="mb-2 text-[10px] text-on-surface-variant wrap-anywhere md:text-xs"
      >
        {{ mangaSubtitle(manga) }}
      </p>
      <details
        v-if="manga?.metadata || sourceSummary"
        class="mb-3 text-[10px] text-on-surface-variant md:text-xs"
        @click.stop
      >
        <summary
          class="inline-flex cursor-pointer items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-outline transition-colors hover:text-primary"
        >
          Release details
        </summary>
        <dl class="mt-2 space-y-1 border-l-2 border-outline-variant/40 pl-2.5 wrap-anywhere">
          <div>
            <dt class="font-bold text-on-surface">Filename</dt>
            <dd>{{ manga.fileName || manga.title }}</dd>
          </div>
          <div v-if="sourceSummary">
            <dt class="font-bold text-on-surface">Available on</dt>
            <dd>{{ sourceSummary }}</dd>
          </div>
          <div v-if="manga.metadata?.group">
            <dt class="font-bold text-on-surface">Group</dt>
            <dd>{{ manga.metadata.group }}</dd>
          </div>
          <div v-if="manga.metadata?.language">
            <dt class="font-bold text-on-surface">Language</dt>
            <dd>{{ manga.metadata.language }}</dd>
          </div>
        </dl>
      </details>
      <div
        class="mt-auto flex items-center justify-between border-t border-outline-variant/15 pt-1.5 md:pt-2"
      >
        <span class="font-mono text-[9px] text-outline md:text-[10px]">{{ stats }}</span>
        <span
          v-if="isOffline"
          class="material-symbols-outlined text-sm text-outline"
          aria-hidden="true"
          >cloud_off</span
        >
        <span
          v-else
          class="material-symbols-outlined text-sm text-primary transition-transform duration-150 group-hover:translate-x-0.5"
          aria-hidden="true"
          >arrow_forward</span
        >
      </div>
    </div>
  </article>
</template>
