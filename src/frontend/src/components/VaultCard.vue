<script setup lang="ts">
import { ref } from 'vue'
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
    class="group relative flex h-full cursor-pointer flex-col border border-outline-variant/25 bg-surface-container-low transition-[background-color,border-color] duration-150 hover:border-outline-variant/60 hover:bg-surface-container-high"
    :class="menuOpen ? 'z-20' : ''"
    @click="handleClick"
  >
    <div
      class="relative flex aspect-3/4 items-center justify-center overflow-hidden bg-surface-container-lowest"
    >
      <img
        :src="coverUrl"
        alt=""
        class="h-full w-full object-cover opacity-80 grayscale transition-[filter,opacity,transform] duration-200 group-hover:scale-[1.02] group-hover:opacity-100 group-hover:grayscale-0"
        loading="lazy"
        decoding="async"
      />
      <span
        class="pointer-events-none absolute left-2 top-2 bg-secondary-container px-2 py-0.5 text-[9px] font-black uppercase tracking-wider text-on-secondary-container"
        >{{ manga.fileExtension }}</span
      >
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
        class="mb-1 overflow-hidden text-xs font-bold uppercase leading-tight tracking-tight transition-colors wrap-anywhere group-hover:text-primary md:mb-2 md:text-lg"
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
        v-if="manga?.metadata"
        class="mb-3 text-[10px] text-on-surface-variant md:text-xs"
        @click.stop
      >
        <summary
          class="inline-flex cursor-pointer items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-outline transition-colors hover:text-primary"
        >
          Release details
        </summary>
        <dl
          class="mt-2 space-y-1 border-l-2 border-outline-variant/40 pl-2.5 wrap-anywhere"
        >
          <div>
            <dt class="font-bold text-on-surface">Filename</dt>
            <dd>{{ manga.fileName || manga.title }}</dd>
          </div>
          <div v-if="manga.metadata.group">
            <dt class="font-bold text-on-surface">Group</dt>
            <dd>{{ manga.metadata.group }}</dd>
          </div>
          <div v-if="manga.metadata.language">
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
          class="material-symbols-outlined text-sm text-primary transition-transform duration-150 group-hover:translate-x-0.5"
          aria-hidden="true"
          >arrow_forward</span
        >
      </div>
    </div>
  </article>
</template>
