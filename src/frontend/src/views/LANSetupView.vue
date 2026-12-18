<script setup lang="ts">
import LANSetupPanel from '../components/LANSetupPanel.vue'
</script>

<template>
  <main class="min-h-dvh bg-surface-container-lowest p-4 text-on-surface md:p-12">
    <section
      class="mx-auto max-w-xl space-y-6 border border-outline-variant/35 border-l-4 border-l-primary-container bg-surface p-6 md:p-8"
    >
      <header class="border-b border-outline-variant/25 pb-5">
        <p class="mb-1.5 font-mono text-[10px] font-bold uppercase tracking-[0.24em] text-secondary">
          OHARA · DEVICE_SYNC
        </p>
        <h1 class="text-3xl font-black uppercase tracking-tight">Connect this device</h1>
      </header>
      <LANSetupPanel />
    </section>
  </main>
</template>
