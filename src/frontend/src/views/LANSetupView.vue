<script setup lang="ts">
import LANSetupPanel from '../components/LANSetupPanel.vue'
</script>

<template>
  <main class="dot-canvas min-h-dvh px-4 py-8 text-fg md:py-12">
    <section class="press-frame mx-auto max-w-xl p-6 md:p-7">
      <header class="mb-6 flex items-end justify-between gap-3 border-b-2 border-line-strong pb-4">
        <div>
          <p class="section-stamp mb-1">OHARA // Local Companion</p>
          <h1 class="font-display text-xl font-bold uppercase tracking-tight text-fg">
            Connect this device
          </h1>
        </div>
        <span class="h-2.5 w-2.5 rounded-full led-accent" aria-hidden="true" />
      </header>

      <LANSetupPanel />
    </section>
  </main>
</template>
