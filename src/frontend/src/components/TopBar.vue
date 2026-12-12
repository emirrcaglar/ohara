<script setup lang="ts">
defineEmits(['toggleSidebar'])
</script>

<template>
  <header
    class="flex md:hidden items-center px-4 h-16 bg-surface-dim z-30 pt-[env(safe-area-inset-top)] box-content"
  >
    <button
      type="button"
      class="btn-icon h-9 w-9"
      aria-label="Toggle sidebar"
      @click="$emit('toggleSidebar')"
    >
      <span class="material-symbols-outlined text-xl" aria-hidden="true">menu</span>
    </button>
    <span class="ml-4 text-xl font-black text-primary-container uppercase tracking-tighter">
      OHARA
    </span>
  </header>
</template>
