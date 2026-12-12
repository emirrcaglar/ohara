<script setup lang="ts">
defineProps<{
  title: string
  folderCount: number
  mediaCount: number
  readOnly?: boolean
}>()
defineEmits<{ createFolder: [] }>()
</script>

<template>
  <header class="mb-5 flex flex-wrap items-center justify-between gap-4">
    <div class="min-w-0">
      <h1
        class="break-words text-2xl font-bold uppercase leading-tight tracking-tight text-on-surface md:text-3xl"
      >
        {{ title }}
      </h1>
      <p class="mt-1 text-xs text-on-surface-variant">
        {{ folderCount.toLocaleString() }} folders <span class="mx-1" aria-hidden="true">/</span>
        {{ mediaCount.toLocaleString() }} files
      </p>
    </div>
    <button
      v-if="!readOnly"
      type="button"
      class="btn-secondary min-h-10 shrink-0 px-3.5 text-[11px] font-bold uppercase tracking-[0.12em]"
      @click="$emit('createFolder')"
    >
      <span class="material-symbols-outlined text-lg text-primary" aria-hidden="true"
        >create_new_folder</span
      >
      <span>New folder</span>
    </button>
  </header>
</template>
