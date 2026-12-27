<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { User } from 'lucide-vue-next'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { getUserPfpUrl } from '../utils/userPfp'

defineOptions({
  name: 'AppTopBar',
})

const emit = defineEmits<{ openAccount: [] }>()

const route = useRoute()
const authStore = useAuthStore()
const deviceStore = useDeviceStore()
const userPfpUrl = computed(() => getUserPfpUrl(authStore.user?.pfp))

const pageLabel = computed(() => {
  if (route.path === '/') return 'OHARA.'
  if (route.path.startsWith('/library')) return 'LIBRARY'
  if (route.path.startsWith('/settings')) return 'SETTINGS'
  if (route.path.startsWith('/logs')) return 'LOGS'
  if (route.path.startsWith('/admin')) return 'APPROVALS'
  return 'OHARA.'
})
</script>

<template>
  <header
    class="md:hidden sticky top-0 z-20 flex h-13 shrink-0 items-center justify-between border-b-2 border-line-strong bg-surface px-4 pt-[env(safe-area-inset-top)]"
  >
    <RouterLink to="/" class="focus-ring flex items-center gap-2 rounded-[2px] py-1 text-fg">
      <span class="h-2 w-2 rounded-full led-accent" aria-hidden="true" />
      <span class="font-display text-sm font-bold uppercase tracking-tight">{{ pageLabel }}</span>
    </RouterLink>

    <div class="flex items-center gap-2">
      <RouterLink
        v-if="!authStore.user?.lan && deviceStore.devices.length > 0"
        to="/settings#pc-library"
        class="focus-ring flex h-8 items-center gap-1.5 rounded-[2px] border border-line-strong bg-elevated px-2 font-mono text-[11px] font-semibold text-fg tabular-nums"
        :aria-label="`${deviceStore.onlineCount} of ${deviceStore.devices.length} devices online`"
      >
        <span
          class="h-1.5 w-1.5 rounded-full"
          :class="deviceStore.onlineCount > 0 ? 'led-online' : 'bg-fg-subtle'"
          aria-hidden="true"
        />
        <span>{{ deviceStore.onlineCount }}/{{ deviceStore.devices.length }}</span>
      </RouterLink>

      <button
        type="button"
        class="focus-ring flex h-8 w-8 items-center justify-center overflow-hidden rounded-[2px] border border-line-strong bg-elevated"
        aria-label="Account"
        @click="emit('openAccount')"
      >
        <img
          v-if="userPfpUrl"
          :src="userPfpUrl"
          class="h-full w-full object-cover"
          alt="User avatar"
        />
        <User v-else class="h-4 w-4 text-fg-muted" :stroke-width="2" aria-hidden="true" />
      </button>
    </div>
  </header>
</template>
