<script setup lang="ts">
import { ArrowRight, ChevronRight, Folder as FolderIcon, X } from 'lucide-vue-next'
import type { Folder } from '../../types/api'

interface MoveDestinationOption {
  id: number | null
  folder: Folder | null
}

defineProps<{
  error?: string | null
  pending?: boolean
  movingSubjectName: string
  moveDestinationOptions: MoveDestinationOption[]
  expandedBreadcrumbs: Set<string>
  folderName: (folder: Folder) => string
  breadcrumbKey: (folder: Folder | null) => string
  breadcrumbParts: (folder: Folder | null) => Folder[]
  visibleBreadcrumbParts: (folder: Folder | null) => Folder[]
  isBreadcrumbCollapsed: (folder: Folder | null) => boolean
}>()

const emit = defineEmits<{
  close: []
  selectDestination: [folderId: number | null]
  toggleBreadcrumb: [folder: Folder | null]
}>()
</script>

<template>
  <section class="fixed inset-0 z-50 flex items-center justify-center p-4">
    <button
      class="absolute inset-0 bg-black/70 backdrop-blur-[2px]"
      type="button"
      aria-label="Close folder move dialog"
      @click="emit('close')"
    />

    <div
      class="press-frame relative flex max-h-[82vh] w-full max-w-lg flex-col overflow-hidden"
      role="dialog"
      aria-modal="true"
      aria-labelledby="move-folder-title"
    >
      <div class="flex items-start justify-between gap-4 border-b-2 border-line-strong px-5 py-4">
        <div class="min-w-0">
          <p class="section-stamp">Relocate</p>
          <h3 id="move-folder-title" class="font-display text-lg font-bold uppercase text-fg">
            Move item
          </h3>
          <p class="mt-0.5 truncate font-mono text-xs text-accent">{{ movingSubjectName }}</p>
        </div>
        <button
          class="btn-icon h-8 w-8 shrink-0"
          type="button"
          aria-label="Close folder move dialog"
          @click="emit('close')"
        >
          <X class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
        </button>
      </div>

      <p
        v-if="error"
        role="alert"
        class="mx-5 mt-4 rounded-[2px] border border-danger bg-danger-soft px-3 py-2 font-mono text-xs text-danger"
      >
        {{ error }}
      </p>

      <div class="flex-1 overflow-y-auto p-3">
        <p
          v-if="moveDestinationOptions.length === 0"
          class="rounded-[2px] bg-elevated px-4 py-6 text-center font-mono text-xs uppercase text-fg-muted"
        >
          No folder destinations available.
        </p>

        <div v-else class="space-y-1.5">
          <div
            v-for="option in moveDestinationOptions"
            :key="option.id ?? 'root'"
            class="flex items-center gap-2"
          >
            <button
              class="focus-ring group flex min-w-0 flex-1 items-center justify-between gap-3 rounded-[2px] border border-line bg-elevated px-3.5 py-2.5 text-left transition-colors hover:border-accent disabled:opacity-45"
              type="button"
              :disabled="pending"
              @click="emit('selectDestination', option.id)"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <FolderIcon class="h-4 w-4 shrink-0 text-accent" :stroke-width="2" aria-hidden="true" />
                  <p class="truncate font-display text-sm font-bold uppercase text-fg group-hover:text-accent">
                    {{ option.folder?.name ?? 'Library (root)' }}
                  </p>
                </div>

                <div
                  class="mt-1 flex flex-wrap items-center gap-1 font-mono text-[10px] text-fg-subtle"
                  :title="option.folder ? folderName(option.folder) : 'Library'"
                >
                  <span>LIBRARY</span>
                  <template v-if="isBreadcrumbCollapsed(option.folder)">
                    <ChevronRight class="h-3 w-3" aria-hidden="true" />
                    <span>…</span>
                  </template>
                  <template v-for="part in visibleBreadcrumbParts(option.folder)" :key="part.id">
                    <ChevronRight class="h-3 w-3" aria-hidden="true" />
                    <span>{{ part.name }}</span>
                  </template>
                </div>
              </div>

              <ArrowRight
                class="h-4 w-4 shrink-0 text-fg-subtle transition-transform group-hover:translate-x-0.5 group-hover:text-accent"
                :stroke-width="2"
                aria-hidden="true"
              />
            </button>

            <button
              v-if="breadcrumbParts(option.folder).length > 2"
              class="btn-ghost shrink-0 text-xs"
              type="button"
              @click="emit('toggleBreadcrumb', option.folder)"
            >
              {{ expandedBreadcrumbs.has(breadcrumbKey(option.folder)) ? 'Less' : 'Path' }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
