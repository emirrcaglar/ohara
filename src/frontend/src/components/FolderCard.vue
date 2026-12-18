<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Folder, MangaRow } from '../types/api'
import { getMangaCoverUrl } from '../api/manga'
import ActionMenu, { type ActionMenuAnchor, type ActionMenuItem } from './ui/ActionMenu.vue'

const props = defineProps<{
  folder: Folder
  coverChapter?: MangaRow
  readOnly?: boolean
  offline?: boolean
  sourceLabel?: string
}>()
const emit = defineEmits<{
  open: [folder: Folder]
  rename: [folder: Folder]
  move: [folder: Folder]
  delete: [folder: Folder, anchor: ActionMenuAnchor]
}>()

const menuOpen = ref(false)
const coverFailed = ref(false)
const coverUrl = computed(() =>
  props.coverChapter ? getMangaCoverUrl(props.coverChapter.id) : null,
)
const hasReadingHistory = computed(() =>
  props.coverChapter?.updatedAt ? Number.isFinite(Date.parse(props.coverChapter.updatedAt)) : false,
)

const menuItems: ActionMenuItem[] = [
  { id: 'rename', label: 'Rename', icon: 'edit' },
  { id: 'move', label: 'Move', icon: 'drive_file_move' },
  { id: 'delete', label: 'Delete', icon: 'delete', danger: true },
]

watch(coverUrl, () => {
  coverFailed.value = false
})

function handleMenuSelect(action: string, anchor: ActionMenuAnchor) {
  if (action === 'rename') emit('rename', props.folder)
  else if (action === 'move') emit('move', props.folder)
  else if (action === 'delete') emit('delete', props.folder, anchor)
}
</script>

<template>
  <article class="group relative flex h-full flex-col pt-2" :class="menuOpen ? 'z-20' : ''">
    <span
      class="absolute inset-x-3 top-0 h-1 bg-surface-container-highest transition-colors duration-150 group-hover:bg-outline-variant/70"
      aria-hidden="true"
    ></span>
    <span
      class="absolute inset-x-1.5 top-1 h-1 bg-surface-container-high transition-colors duration-150 group-hover:bg-surface-container-highest"
      aria-hidden="true"
    ></span>
    <button
      type="button"
      class="flex h-full w-full cursor-pointer flex-col border border-outline-variant/25 bg-surface-container-low text-left transition-[background-color,border-color] duration-150 hover:border-outline-variant/60 hover:bg-surface-container-high focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      :aria-label="`Open folder ${folder.name}`"
      @click="emit('open', folder)"
    >
      <div
        class="relative flex aspect-3/4 w-full items-center justify-center overflow-hidden bg-surface-container-lowest"
      >
        <img
          v-if="coverUrl && !coverFailed"
          :src="coverUrl"
          alt=""
          class="absolute inset-0 h-full w-full object-cover grayscale transition-[filter,opacity,transform] duration-200"
          :class="
            offline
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
          <span class="material-symbols-outlined text-2xl opacity-45" aria-hidden="true"
            >folder</span
          >
          <span class="text-[10px] uppercase tracking-wider opacity-80">{{
            coverFailed
              ? 'Cover unavailable'
              : folder.objectCount === 0
                ? 'Empty folder'
                : 'No manga available'
          }}</span>
        </div>
        <span
          v-if="offline"
          class="absolute bottom-2 left-2 inline-flex items-center gap-1.5 border border-outline-variant/40 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface-variant backdrop-blur-sm"
        >
          <span class="h-1.5 w-1.5 shrink-0 bg-outline" aria-hidden="true" />
          Offline
        </span>
        <span
          v-else-if="coverUrl && !coverFailed && hasReadingHistory"
          class="absolute bottom-2 left-2 border border-outline-variant/35 bg-surface-container-lowest/90 px-2 py-0.5 text-[9px] font-bold uppercase tracking-wider text-on-surface backdrop-blur-sm"
          >Latest read</span
        >
        <span
          v-else-if="sourceLabel"
          class="absolute bottom-2 left-2 inline-flex max-w-[calc(100%-1rem)] items-center gap-1.5 border border-outline-variant/35 bg-surface-container-lowest/90 px-2 py-0.5 font-mono text-[9px] font-bold uppercase tracking-wider text-on-surface backdrop-blur-sm"
        >
          <span class="h-1.5 w-1.5 shrink-0 bg-primary-container" aria-hidden="true" />
          <span class="truncate">{{ sourceLabel }}</span>
        </span>
      </div>
      <div class="flex w-full min-w-0 flex-1 flex-col p-3">
        <h3
          class="mb-3 line-clamp-2 break-words text-xs font-bold uppercase leading-tight tracking-tight text-on-surface transition-colors group-hover:text-primary md:text-sm"
          :title="folder.name"
        >
          {{ folder.name }}
        </h3>
        <div
          class="mt-auto flex items-center justify-between gap-2 border-t border-outline-variant/15 pt-2"
        >
          <span class="font-mono text-[10px] text-on-surface-variant"
            >{{ folder.objectCount.toLocaleString() }}
            {{ folder.objectCount === 1 ? 'item' : 'items' }}</span
          >
          <span
            class="material-symbols-outlined text-base text-primary transition-transform duration-150 group-hover:translate-x-0.5"
            aria-hidden="true"
            >chevron_right</span
          >
        </div>
      </div>
    </button>
    <div v-if="!readOnly" class="absolute right-2 top-4">
      <ActionMenu
        :label="`Actions for ${folder.name}`"
        :items="menuItems"
        @select="handleMenuSelect"
        @open-change="menuOpen = $event"
      />
    </div>
  </article>
</template>
