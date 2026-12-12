<script setup lang="ts">
import LANSetupPanel from '../components/LANSetupPanel.vue'
</script>

<template>
  <main class="min-h-dvh bg-surface-container-lowest p-6 text-on-surface md:p-12">
    <section class="mx-auto max-w-xl space-y-5 border-l-4 border-primary-container bg-surface p-6">
      <header>
        <p class="mb-1 text-xs font-bold uppercase tracking-widest text-secondary">
          Ohara · PC library
        </p>
        <h1 class="text-3xl font-black uppercase tracking-tight">Read from this PC</h1>
      </header>
      <LANSetupPanel />
    </section>
  </main>
</template>
