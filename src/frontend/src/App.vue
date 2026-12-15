<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import Sidebar from './components/Sidebar.vue'
import TopBar from './components/TopBar.vue'
import { useAuthStore } from './stores/auth'
import { useUploadStore } from './stores/upload'

const authStore = useAuthStore()
const uploadStore = useUploadStore()
watch(
  () => (authStore.user?.lan ? null : (authStore.user?.id ?? null)),
  (id) => uploadStore.initialize(id),
  { immediate: true },
)
const sidebarOpen = ref(false)
const route = useRoute()
// On direct reader entry, give the first image a head start over the avatar.
const avatarReady = ref(false)
function onContentImage(event: Event) {
  if (avatarReady.value) return
  const image = event.target
  if (image instanceof HTMLImageElement && image.getAttribute('fetchpriority') === 'high') {
    avatarReady.value = true
  }
}

watch(
  () => route.matched,
  (matched) => {
    if (matched.length && route.path !== '/reader') avatarReady.value = true
  },
  { immediate: true },
)

const VIEWPORT_LOCKED =
  'width=device-width, initial-scale=1.0, viewport-fit=cover, maximum-scale=1.0, user-scalable=no'
const VIEWPORT_ZOOMABLE =
  'width=device-width, initial-scale=1.0, viewport-fit=cover, maximum-scale=5.0, user-scalable=yes'

watch(
  () => route.path,
  (path) => {
    const meta = document.querySelector('meta[name="viewport"]')
    if (meta) meta.setAttribute('content', path === '/reader' ? VIEWPORT_ZOOMABLE : VIEWPORT_LOCKED)
  },
  { immediate: true },
)
</script>

<template>
  <div
    class="min-h-dvh bg-background text-on-surface font-sans selection:bg-primary-container selection:text-on-primary-container"
  >
    <div class="digital-grain"></div>

    <template v-if="route.meta.fullscreen">
      <RouterView />
    </template>

    <template v-else>
      <div
        v-if="sidebarOpen"
        class="md:hidden fixed inset-0 bg-black/50 z-30"
        @click="sidebarOpen = false"
      ></div>

      <Sidebar :open="sidebarOpen" :avatar-ready="avatarReady" @close="sidebarOpen = false" />

      <main class="md:ml-64 flex h-dvh flex-col bg-surface">
        <TopBar @toggleSidebar="sidebarOpen = !sidebarOpen" />

        <div
          class="flex-1 min-h-0 flex flex-col overflow-clip"
          @load.capture="onContentImage"
          @error.capture="onContentImage"
        >
          <RouterView :key="route.path === '/reader' ? String(route.query.manga) : undefined" />
        </div>
      </main>
    </template>
  </div>
</template>

<style>
/* Custom scrollbar */
::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}
::-webkit-scrollbar-track {
  background: var(--color-surface-dim);
}
::-webkit-scrollbar-thumb {
  background: var(--color-outline-variant);
}
::-webkit-scrollbar-thumb:hover {
  background: var(--color-primary-container);
}
</style>
