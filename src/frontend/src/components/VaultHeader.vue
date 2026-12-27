<script setup lang="ts">
import { ArrowUpDown, FolderPlus, Upload } from 'lucide-vue-next'

defineProps<{
  title: string
  folderCount: number
  mediaCount: number
  readOnly?: boolean
  localLibrary?: boolean
  activeTransferCount?: number
}>()

defineEmits<{
  createFolder: []
  upload: []
  openTransfers: []
}>()
</script>

<template>
  <header class="mb-6 flex flex-wrap items-end justify-between gap-4 border-b-2 border-line-strong pb-4">
    <div class="min-w-0">
      <p class="section-stamp mb-1">
        {{ folderCount.toLocaleString() }} {{ folderCount === 1 ? 'Folder' : 'Folders' }} ·
        {{ mediaCount.toLocaleString() }} {{ mediaCount === 1 ? 'Chapter' : 'Chapters' }}
      </p>
      <h1 class="truncate font-display text-2xl font-bold uppercase tracking-tight leading-none text-fg md:text-3xl">
        {{ title }}
      </h1>
    </div>

    <div v-if="!localLibrary" class="flex flex-wrap items-center gap-2">
      <button v-if="!readOnly" type="button" class="btn-secondary" @click="$emit('createFolder')">
        <FolderPlus class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        <span>New folder</span>
      </button>

      <button v-if="!readOnly" type="button" class="btn-primary" @click="$emit('upload')">
        <Upload class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
        <span>Upload</span>
      </button>

      <button
        type="button"
        class="btn-secondary relative"
        aria-label="Open active transfers panel"
        @click="$emit('openTransfers')"
      >
        <ArrowUpDown class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
        <span class="hidden sm:inline">Transfers</span>
        <span
          v-if="(activeTransferCount ?? 0) > 0"
          class="inline-flex h-4 min-w-4 items-center justify-center rounded-[2px] bg-accent px-1 font-mono text-[10px] font-bold text-accent-fg tabular-nums"
        >
          {{ activeTransferCount }}
        </span>
      </button>
    </div>
  </header>
</template>
