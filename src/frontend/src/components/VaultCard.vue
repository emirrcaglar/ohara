<script setup lang="ts">
import { ref } from 'vue'
import type { MangaRow } from '../types/api'
import { mangaTitle, mangaSubtitle } from '../utils/mangaMetadata'
const props = defineProps<{
  manga: MangaRow
  coverUrl?: string
  stats?: string
  category?: string
  readOnly?: boolean
}>()

interface MenuAnchor {
  top: number
  right: number
}

const emit = defineEmits<{
  click: [item: MangaRow]
  move: [item: MangaRow]
  delete: [item: MangaRow, anchor: MenuAnchor]
}>()

const menuOpen = ref(false)

function handleClick() {
  if (menuOpen.value) {
    menuOpen.value = false
    return
  }

  emit('click', props.manga)
}

function toggleMenu() {
  menuOpen.value = !menuOpen.value
}

function moveItem() {
  menuOpen.value = false
  emit('move', props.manga)
}

function menuAnchor(event: MouseEvent): MenuAnchor {
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  return {
    top: rect.top,
    right: window.innerWidth - rect.right,
  }
}

function deleteItem(event: MouseEvent) {
  menuOpen.value = false
  emit('delete', props.manga, menuAnchor(event))
}
</script>

<template>
  <div
    class="group h-full bg-surface-container-low transition-none flex flex-col hover:bg-surface-container-high cursor-pointer"
    @click="handleClick"
  >
    <div
      class="aspect-3/4 overflow-hidden bg-surface-container-lowest relative flex items-center justify-center"
    >
      <img
        :src="coverUrl"
        class="w-full h-full object-cover opacity-80 group-hover:opacity-100 transition-opacity grayscale group-hover:grayscale-0"
        loading="lazy"
        decoding="async"
      />
      <div class="absolute top-0 right-0 p-2 flex items-start gap-2">
        <span
          class="bg-secondary-container text-on-secondary-container px-2 py-1 text-[9px] font-black uppercase"
          >{{ manga.fileExtension }}</span
        >

        <div v-if="!readOnly" class="relative">
          <button
            class="flex h-7 w-7 items-center justify-center bg-surface-container-high/90 text-on-surface transition-colors hover:bg-surface-container-highest"
            type="button"
            aria-label="Open manga actions"
            @click.stop="toggleMenu"
          >
            <span class="material-symbols-outlined text-base">more_vert</span>
          </button>

          <div
            v-if="menuOpen"
            class="absolute right-0 top-8 z-20 min-w-28 border border-outline-variant/25 bg-surface-container-highest py-1 shadow-xl"
            @click.stop
          >
            <button
              class="flex w-full items-center gap-2 px-3 py-2 text-left text-[10px] font-bold uppercase tracking-wider text-on-surface transition-colors hover:bg-surface-container-high"
              type="button"
              @click="moveItem"
            >
              <span class="material-symbols-outlined text-sm">drive_file_move</span>
              Move
            </button>
            <button
              class="flex w-full items-center gap-2 px-3 py-2 text-left text-[10px] font-bold uppercase tracking-wider text-error transition-colors hover:bg-error/10"
              type="button"
              @click="deleteItem"
            >
              <span class="material-symbols-outlined text-sm">delete</span>
              Delete
            </button>
          </div>
        </div>
      </div>
    </div>

    <div class="p-2 md:p-4 relative flex flex-1 flex-col">
      <p class="hidden md:block text-[9px] text-secondary font-bold tracking-widest uppercase mb-1">
        {{ category }}
      </p>
      <h3
        :title="manga.fileName || manga.title"
        class="font-bold text-xs md:text-lg leading-tight mb-1 md:mb-2 tracking-tight group-hover:text-primary transition-colors uppercase overflow-hidden wrap-anywhere"
      >
        {{ mangaTitle(manga) }}
      </h3>
      <p
        v-if="mangaSubtitle(manga)"
        class="mb-2 text-[10px] md:text-xs text-on-surface-variant wrap-anywhere"
      >
        {{ mangaSubtitle(manga) }}
      </p>
      <details
        v-if="manga?.metadata"
        class="mb-3 text-[10px] md:text-xs text-on-surface-variant"
        @click.stop
      >
        <summary class="cursor-pointer hover:text-primary">Release details</summary>
        <dl class="mt-2 space-y-1 wrap-anywhere">
          <div>
            <dt class="font-bold">Filename</dt>
            <dd>{{ manga.fileName || manga.title }}</dd>
          </div>
          <div v-if="manga.metadata.group">
            <dt class="font-bold">Group</dt>
            <dd>{{ manga.metadata.group }}</dd>
          </div>
          <div v-if="manga.metadata.language">
            <dt class="font-bold">Language</dt>
            <dd>{{ manga.metadata.language }}</dd>
          </div>
        </dl>
      </details>
      <div
        class="mt-auto flex justify-between items-center pt-1 md:pt-2 border-t border-outline-variant/15"
      >
        <span class="text-[9px] md:text-[10px] font-mono text-outline">{{ stats }}</span>
        <span class="material-symbols-outlined text-sm text-primary">arrow_forward</span>
      </div>
    </div>
  </div>
</template>
