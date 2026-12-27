<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { House, Library, Settings, ShieldCheck, Terminal } from 'lucide-vue-next'
import { useAuthStore } from '../stores/auth'

const route = useRoute()
const authStore = useAuthStore()

const navItems = computed(() => {
  const items = [
    { name: 'Home', icon: House, path: '/' },
    { name: 'Library', icon: Library, path: '/library' },
    { name: 'Settings', icon: Settings, path: '/settings' },
  ]
  if (authStore.user?.role === 'admin') {
    items.push(
      { name: 'Approvals', icon: ShieldCheck, path: '/admin/approvals' },
      { name: 'Logs', icon: Terminal, path: '/logs' },
    )
  }
  return items
})

function isActive(path: string) {
  if (path === '/') return route.path === '/'
  return route.path === path || route.path.startsWith(`${path}/`)
}
</script>

<template>
  <nav
    class="md:hidden shrink-0 border-t-2 border-line-strong bg-surface pb-[env(safe-area-inset-bottom)]"
    aria-label="Mobile navigation"
  >
    <div class="flex h-14 items-stretch justify-around px-1">
      <RouterLink
        v-for="item in navItems"
        :key="item.path"
        :to="item.path"
        class="focus-ring relative flex min-w-12 flex-1 flex-col items-center justify-center gap-0.5 px-1 font-mono text-[10px] font-bold uppercase tracking-wider transition-colors"
        :class="isActive(item.path) ? 'text-accent' : 'text-fg-muted hover:text-fg'"
      >
        <span
          v-if="isActive(item.path)"
          class="absolute inset-x-3 top-0 h-[2.5px] bg-accent"
          aria-hidden="true"
        />
        <component
          :is="item.icon"
          class="h-[18px] w-[18px]"
          :stroke-width="isActive(item.path) ? 2.2 : 1.75"
          aria-hidden="true"
        />
        <span class="truncate">{{ item.name }}</span>
      </RouterLink>
    </div>
  </nav>
</template>
