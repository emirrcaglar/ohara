<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CloudUpload, Folder as FolderIcon } from 'lucide-vue-next'
import type { Folder, MangaRow } from '../types/api'
import { getMangaCoverUrl } from '../api/manga'
import ActionMenu, { type ActionMenuAnchor, type ActionMenuItem } from './ui/ActionMenu.vue'

const props = defineProps<{
  folder: Folder
  coverChapter?: MangaRow
  readOnly?: boolean
  offline?: boolean
  sourceLabel?: string
  uploadableCount?: number
  index?: number
}>()

const emit = defineEmits<{
  open: [folder: Folder]
  rename: [folder: Folder]
  move: [folder: Folder]
  delete: [folder: Folder, anchor: ActionMenuAnchor]
  uploadFolder: [folder: Folder]
}>()

const menuOpen = ref(false)
const coverFailed = ref(false)
const coverUrl = computed(() =>
  props.coverChapter ? getMangaCoverUrl(props.coverChapter.id) : null,
)
const hasReadingHistory = computed(() =>
  props.coverChapter?.updatedAt ? Number.isFinite(Date.parse(props.coverChapter.updatedAt)) : false,
)

const menuItems = computed<ActionMenuItem[]>(() => [
  ...((props.uploadableCount ?? 0) > 0
    ? [{ id: 'upload_local', label: 'Upload local', icon: 'cloud_upload' }]
    : []),
  { id: 'rename', label: 'Rename', icon: 'edit' },
  { id: 'move', label: 'Move', icon: 'drive_file_move' },
  { id: 'delete', label: 'Delete', icon: 'delete', danger: true },
])

watch(coverUrl, () => {
  coverFailed.value = false
})

function handleMenuSelect(action: string, anchor: ActionMenuAnchor) {
  if (action === 'upload_local') emit('uploadFolder', props.folder)
  else if (action === 'rename') emit('rename', props.folder)
  else if (action === 'move') emit('move', props.folder)
  else if (action === 'delete') emit('delete', props.folder, anchor)
}
</script>

<template>
  <article class="group relative flex flex-col pt-1.5" :class="menuOpen ? 'z-20' : ''">
    <!-- Hardware stacked tab strip -->
    <span
      class="pointer-events-none absolute inset-x-2 top-0 h-1.5 rounded-t-[2px] border border-b-0 border-line-strong bg-elevated transition-colors group-hover:bg-accent"
      aria-hidden="true"
    />

    <button
      type="button"
      class="press-card-interactive focus-ring flex h-full w-full flex-col p-2 text-left"
      :aria-label="`Open folder ${folder.name}`"
      @click="emit('open', folder)"
    >
      <div class="relative aspect-[2/3] w-full overflow-hidden rounded-[1px] border border-line bg-elevated">
        <img
          v-if="coverUrl && !coverFailed"
          :src="coverUrl"
          alt=""
          class="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
          :class="offline ? 'opacity-45 grayscale' : ''"
          loading="lazy"
          decoding="async"
          @error="coverFailed = true"
        />
        <div
          v-else
          class="flex h-full w-full flex-col items-center justify-center gap-2 px-3 text-center text-fg-subtle"
        >
          <FolderIcon class="h-7 w-7" :stroke-width="1.75" aria-hidden="true" />
          <span class="font-mono text-[10px] uppercase tracking-wider">
            {{
              coverFailed
                ? 'NO COVER'
                : folder.objectCount === 0
                  ? 'EMPTY'
                  : 'NO COVER'
            }}
          </span>
        </div>

        <span
          v-if="typeof index === 'number'"
          class="pointer-events-none absolute left-1.5 top-1.5 rounded-[1px] bg-black/80 px-1.5 py-0.5 font-mono text-[10px] font-bold text-white tabular-nums"
        >
          {{ String(index + 1).padStart(2, '0') }}
        </span>

        <span
          v-if="offline"
          class="absolute bottom-1.5 left-1.5 rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white/85"
        >
          OFFLINE
        </span>
        <span
          v-else-if="coverUrl && !coverFailed && hasReadingHistory"
          class="absolute bottom-1.5 left-1.5 rounded-[1px] bg-accent px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-accent-fg"
        >
          RECENT
        </span>
        <span
          v-else-if="sourceLabel"
          class="absolute bottom-1.5 left-1.5 inline-flex max-w-[calc(100%-0.75rem)] items-center gap-1 rounded-[1px] bg-black/85 px-1.5 py-0.5 font-mono text-[9px] font-bold uppercase text-white"
        >
          <span class="h-1.5 w-1.5 shrink-0 rounded-full led-online" aria-hidden="true" />
          <span class="truncate">{{ sourceLabel }}</span>
        </span>
      </div>

      <div class="mt-2.5 flex min-w-0 flex-1 flex-col px-0.5">
        <h3
          class="line-clamp-2 font-display text-xs font-bold uppercase leading-snug tracking-tight text-fg transition-colors group-hover:text-accent"
          :title="folder.name"
        >
          {{ folder.name }}
        </h3>
        <div class="mt-auto flex items-center justify-between pt-1.5 font-mono text-[10px] font-semibold uppercase text-fg-subtle tabular-nums">
          <span>{{ folder.objectCount.toLocaleString() }} {{ folder.objectCount === 1 ? 'ITEM' : 'ITEMS' }}</span>
          <span class="h-1.5 w-1.5 rounded-full" :class="offline ? 'bg-fg-subtle' : 'bg-accent'" aria-hidden="true" />
        </div>
      </div>
    </button>

    <div
      v-if="!readOnly"
      class="absolute right-3.5 top-5 transition-opacity md:opacity-0 md:group-hover:opacity-100"
      :class="menuOpen ? 'md:opacity-100' : ''"
    >
      <ActionMenu
        :label="`Actions for ${folder.name}`"
        :items="menuItems"
        @select="handleMenuSelect"
        @open-change="menuOpen = $event"
      />
    </div>

    <button
      v-else-if="(uploadableCount ?? 0) > 0"
      type="button"
      class="focus-ring absolute right-3.5 top-5 z-10 flex h-8 items-center gap-1 rounded-[2px] border border-line-strong bg-surface/95 px-2 font-mono text-[10px] font-bold uppercase tracking-wider text-fg transition-colors hover:border-accent hover:bg-accent hover:text-accent-fg"
      :title="`Upload ${uploadableCount} ${uploadableCount === 1 ? 'chapter' : 'chapters'} to server`"
      :aria-label="`Upload ${folder.name} to server`"
      @click.stop="emit('uploadFolder', folder)"
    >
      <CloudUpload class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
      <span>Upload</span>
    </button>
  </article>
</template>
