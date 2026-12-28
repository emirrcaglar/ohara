<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import BottomNav from './components/BottomNav.vue'
import Sidebar from './components/Sidebar.vue'
import TopBar from './components/TopBar.vue'
import UserModal from './components/UserModal.vue'
import LibraryTransfersPanel from './components/library/LibraryTransfersPanel.vue'
import UploadStatusPill from './components/uploads/UploadStatusPill.vue'
import { useAuthStore } from './stores/auth'
import { useDeviceStore } from './stores/devices'
import { useUploadStore } from './stores/upload'

const authStore = useAuthStore()
const uploadStore = useUploadStore()
const deviceStore = useDeviceStore()
const route = useRoute()

const showAccountModal = ref(false)
const isReaderRoute = computed(() => route.path === '/reader')
const isFullscreen = computed(() => Boolean(route.meta.fullscreen) || isReaderRoute.value)
const uploadsEnabled = computed(() => Boolean(authStore.user && !authStore.user.lan))

watch(
  () => (authStore.user?.lan ? null : (authStore.user?.id ?? null)),
  (id) => {
    uploadStore.initialize(id)
    if (id !== null) {
      if (!deviceStore.hasLoaded) {
        void deviceStore.fetchDevices(true).catch(() => {})
      }
      deviceStore.connectEvents()
    }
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
  <div class="min-h-dvh bg-canvas text-fg font-sans selection:bg-accent selection:text-accent-fg">
    <div v-if="authStore.isInitializing || route.matched.length === 0" class="min-h-dvh bg-canvas" />

    <template v-else-if="isFullscreen">
      <RouterView :key="isReaderRoute ? String(route.query.manga) : undefined" />
    </template>

    <template v-else>
      <div class="flex h-dvh w-full overflow-hidden">
        <Sidebar @open-account="showAccountModal = true" />

        <div class="dot-canvas flex min-w-0 flex-1 flex-col">
          <TopBar @open-account="showAccountModal = true" />

          <div class="flex min-h-0 flex-1 flex-col overflow-clip">
            <RouterView />
          </div>

          <BottomNav />
        </div>
      </div>

      <UserModal :open="showAccountModal" @close="showAccountModal = false" />
    </template>

    <UploadStatusPill v-if="uploadsEnabled && !isFullscreen" :uploadStore="uploadStore" />
    <LibraryTransfersPanel
      v-if="uploadsEnabled && uploadStore.panelOpen"
      :uploadStore="uploadStore"
      @close="uploadStore.closePanel()"
    />
  </div>
</template>
