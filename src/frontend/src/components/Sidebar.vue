<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  House,
  Laptop,
  Library,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  ShieldCheck,
  Terminal,
  User,
} from 'lucide-vue-next'
import { useAuthStore } from '../stores/auth'
import { useDeviceStore } from '../stores/devices'
import { getUserPfpUrl } from '../utils/userPfp'

defineOptions({
  name: 'AppSidebar',
})

const emit = defineEmits<{ openAccount: [] }>()

const COLLAPSE_KEY = 'ohara:sidebar-collapsed'
function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSE_KEY) === '1'
  } catch {
    return false
  }
}

const collapsed = ref(readCollapsed())
const route = useRoute()
const authStore = useAuthStore()
const deviceStore = useDeviceStore()

const userPfpUrl = computed(() => getUserPfpUrl(authStore.user?.pfp))
const isAdmin = computed(() => authStore.user?.role === 'admin')

const primaryNav = [
  { name: 'Home', icon: House, path: '/' },
  { name: 'Library', icon: Library, path: '/library' },
  { name: 'Settings', icon: Settings, path: '/settings' },
]

const adminNav = [
  { name: 'Approvals', icon: ShieldCheck, path: '/admin/approvals' },
  { name: 'Logs', icon: Terminal, path: '/logs' },
]

function toggleCollapsed() {
  collapsed.value = !collapsed.value
  try {
    localStorage.setItem(COLLAPSE_KEY, collapsed.value ? '1' : '0')
  } catch {
    // Ignore storage failures.
  }
}

function isActive(path: string) {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}
</script>

<template>
  <aside
    class="hidden shrink-0 flex-col border-r-2 border-line-strong bg-surface transition-[width] duration-200 ease-out md:flex"
    :class="collapsed ? 'w-16' : 'w-56'"
  >
    <div
      class="flex h-14 items-center border-b-2 border-line-strong"
      :class="collapsed ? 'justify-center px-2' : 'justify-between px-4'"
    >
      <RouterLink
        v-if="!collapsed"
        to="/"
        class="focus-ring flex items-center gap-2 rounded-[2px] py-1 text-fg transition-opacity hover:opacity-80"
      >
        <span class="h-2.5 w-2.5 rounded-full led-accent" aria-hidden="true" />
        <span class="font-display text-base font-bold uppercase tracking-tight">
          OHARA<span class="text-accent">.</span>
        </span>
      </RouterLink>

      <button
        type="button"
        class="btn-icon h-8 w-8"
        :aria-label="collapsed ? 'Expand sidebar' : 'Collapse sidebar'"
        :title="collapsed ? 'Expand sidebar' : 'Collapse sidebar'"
        @click="toggleCollapsed"
      >
        <PanelLeftOpen v-if="collapsed" class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
        <PanelLeftClose v-else class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
      </button>
    </div>

    <nav class="flex flex-1 flex-col gap-1 overflow-y-auto p-2.5" aria-label="Primary">
      <RouterLink
        v-for="item in primaryNav"
        :key="item.path"
        :to="item.path"
        :title="collapsed ? item.name : undefined"
        class="focus-ring flex h-9 items-center rounded-[2px] border font-mono text-xs font-semibold uppercase tracking-wider transition-colors"
        :class="[
          collapsed ? 'justify-center px-0' : 'gap-2.5 px-2.5',
          isActive(item.path)
            ? 'border-accent bg-accent text-accent-fg'
            : 'border-transparent text-fg-muted hover:border-line hover:bg-elevated hover:text-fg',
        ]"
      >
        <component
          :is="item.icon"
          class="h-4 w-4 shrink-0"
          :stroke-width="isActive(item.path) ? 2.2 : 1.75"
          aria-hidden="true"
        />
        <span v-if="!collapsed" class="truncate">{{ item.name }}</span>
      </RouterLink>

      <template v-if="isAdmin">
        <div class="my-2.5 border-t border-line" />
        <p v-if="!collapsed" class="section-stamp px-2.5 pb-1">Admin // Sys</p>
        <RouterLink
          v-for="item in adminNav"
          :key="item.path"
          :to="item.path"
          :title="collapsed ? item.name : undefined"
          class="focus-ring flex h-9 items-center rounded-[2px] border font-mono text-xs font-semibold uppercase tracking-wider transition-colors"
          :class="[
            collapsed ? 'justify-center px-0' : 'gap-2.5 px-2.5',
            isActive(item.path)
              ? 'border-accent bg-accent text-accent-fg'
              : 'border-transparent text-fg-muted hover:border-line hover:bg-elevated hover:text-fg',
          ]"
        >
          <component
            :is="item.icon"
            class="h-4 w-4 shrink-0"
            :stroke-width="isActive(item.path) ? 2.2 : 1.75"
            aria-hidden="true"
          />
          <span v-if="!collapsed" class="truncate">{{ item.name }}</span>
        </RouterLink>
      </template>
    </nav>

    <div class="flex flex-col gap-2 border-t-2 border-line-strong p-2.5">
      <RouterLink
        v-if="!authStore.user?.lan && deviceStore.devices.length > 0"
        to="/settings#pc-library"
        :title="`${deviceStore.onlineCount}/${deviceStore.devices.length} devices online`"
        class="focus-ring flex items-center rounded-[2px] border border-line bg-elevated font-mono text-[11px] font-semibold uppercase tracking-wider transition-colors hover:border-line-strong"
        :class="collapsed ? 'h-9 justify-center px-0' : 'justify-between gap-2 px-2.5 py-2'"
      >
        <span class="flex min-w-0 items-center gap-2">
          <span
            class="h-2 w-2 shrink-0 rounded-full"
            :class="deviceStore.onlineCount > 0 ? 'led-online' : 'bg-fg-subtle'"
            aria-hidden="true"
          />
          <span v-if="!collapsed" class="truncate text-fg tabular-nums">
            {{ deviceStore.onlineCount }}/{{ deviceStore.devices.length }} SYNC
          </span>
        </span>
        <Laptop v-if="!collapsed" class="h-3.5 w-3.5 shrink-0 text-fg-muted" :stroke-width="2" aria-hidden="true" />
      </RouterLink>

      <button
        type="button"
        class="focus-ring flex items-center rounded-[2px] border border-transparent text-left transition-colors hover:border-line hover:bg-elevated"
        :class="collapsed ? 'h-10 justify-center px-0' : 'gap-2.5 px-2 py-1.5'"
        aria-label="Account"
        :title="collapsed ? authStore.user?.username || 'Account' : undefined"
        @click="emit('openAccount')"
      >
        <div
          class="flex h-7 w-7 shrink-0 items-center justify-center overflow-hidden rounded-[2px] border border-line-strong bg-elevated"
        >
          <img
            v-if="userPfpUrl"
            :src="userPfpUrl"
            class="h-full w-full object-cover"
            alt="User avatar"
          />
          <User v-else class="h-3.5 w-3.5 text-fg-muted" :stroke-width="2" aria-hidden="true" />
        </div>
        <div v-if="!collapsed" class="min-w-0 flex-1">
          <p class="truncate font-display text-xs font-bold uppercase tracking-tight text-fg">
            {{ authStore.user?.username || 'Account' }}
          </p>
          <p class="truncate font-mono text-[10px] uppercase tracking-wider text-fg-subtle">
            {{ authStore.user?.lan ? 'LOCAL LAN' : authStore.user?.role || 'MEMBER' }}
          </p>
        </div>
      </button>
    </div>
  </aside>
</template>
