<script setup lang="ts">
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
      class="absolute inset-0 bg-surface-container-lowest/70 backdrop-blur-sm"
      type="button"
      aria-label="Close folder move dialog"
      @click="emit('close')"
    ></button>

    <div
      class="relative w-full max-w-2xl border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-3 shadow-[0_20px_48px_rgba(0,0,0,0.55)] backdrop-blur-md"
      role="dialog"
      aria-modal="true"
      aria-labelledby="move-folder-title"
    >
      <div class="bg-surface-container-low p-5 md:p-6">
        <div class="flex items-start justify-between gap-6">
          <div>
            <p class="text-[9px] font-black uppercase tracking-widest text-secondary">Folders</p>
            <h3
              id="move-folder-title"
              class="mt-1 text-2xl font-black uppercase italic tracking-tighter text-on-surface"
            >
              Move_Target
            </h3>
          </div>
          <button
            class="btn-icon h-9 w-9"
            type="button"
            aria-label="Close folder move dialog"
            @click="emit('close')"
          >
            <span class="material-symbols-outlined text-lg" aria-hidden="true">close</span>
          </button>
        </div>

        <div class="mt-5 border border-outline-variant/25 bg-surface-container-lowest p-4">
          <p class="text-[9px] font-black uppercase tracking-widest text-secondary">Object</p>
          <p
            class="mt-1 truncate text-lg font-black uppercase tracking-tight text-primary-container"
          >
            {{ movingSubjectName }}
          </p>
        </div>
      </div>

      <p
        v-if="error"
        role="alert"
        class="mt-3 bg-error-container p-4 text-sm text-on-error-container"
      >
        {{ error }}
      </p>

      <div class="mt-3 max-h-[60vh] overflow-y-auto bg-surface-container-low p-3">
        <p
          v-if="moveDestinationOptions.length === 0"
          class="bg-surface-container-lowest p-5 text-xs font-bold uppercase tracking-widest text-on-surface-variant"
        >
          No folder destinations available
        </p>

        <div v-else class="space-y-2">
          <div
            v-for="option in moveDestinationOptions"
            :key="option.id ?? 'root'"
            class="grid gap-2 bg-surface-container-lowest p-2 md:grid-cols-[1fr_auto]"
          >
            <button
              class="group sharp-focus flex items-center justify-between gap-4 border border-outline-variant/30 border-l-2 border-l-transparent bg-surface-container-high p-4 text-left transition-[background-color,border-color] duration-150 hover:border-outline-variant/65 hover:border-l-primary-container hover:bg-surface-container-highest disabled:opacity-40"
              type="button"
              :disabled="pending"
              @click="emit('selectDestination', option.id)"
            >
              <div class="min-w-0 flex-1">
                <p class="text-[9px] font-black uppercase tracking-widest text-secondary">
                  Destination
                </p>
                <p
                  class="mt-1 truncate text-base font-black uppercase tracking-tight text-on-surface transition-colors group-hover:text-primary"
                >
                  {{ option.folder?.name ?? 'Library' }}
                </p>

                <div
                  class="mt-3 flex flex-wrap items-center gap-1 text-[10px] font-bold uppercase tracking-widest text-on-surface-variant"
                  :title="option.folder ? folderName(option.folder) : 'Library'"
                >
                  <span class="bg-surface-container-low px-2 py-1 text-primary-container">
                    Library
                  </span>
                  <template v-if="isBreadcrumbCollapsed(option.folder)">
                    <span class="material-symbols-outlined text-[13px] text-primary-container">
                      chevron_right
                    </span>
                    <span class="bg-surface-container-low px-2 py-1">…</span>
                  </template>
                  <template v-for="part in visibleBreadcrumbParts(option.folder)" :key="part.id">
                    <span class="material-symbols-outlined text-[13px] text-primary-container">
                      chevron_right
                    </span>
                    <span class="bg-surface-container-low px-2 py-1">{{ part.name }}</span>
                  </template>
                </div>
              </div>
              <span
                class="material-symbols-outlined shrink-0 text-lg text-outline transition-[color,transform] duration-150 group-hover:translate-x-0.5 group-hover:text-primary-container"
                aria-hidden="true"
              >
                arrow_forward
              </span>
            </button>

            <button
              v-if="breadcrumbParts(option.folder).length > 2"
              class="btn-secondary px-3 py-3 text-[10px] font-black uppercase tracking-widest text-primary-container"
              type="button"
              @click="emit('toggleBreadcrumb', option.folder)"
            >
              {{ expandedBreadcrumbs.has(breadcrumbKey(option.folder)) ? 'Collapse' : 'Expand' }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
