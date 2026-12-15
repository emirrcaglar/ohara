<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { House, Library, Settings, Terminal, ShieldCheck } from 'lucide-vue-next'
import { useAuthStore } from '../stores/auth'
import { getUserPfpUrl } from '../utils/userPfp'
import UserModal from './UserModal.vue'

defineOptions({
  name: 'AppSidebar',
})

const props = defineProps<{ open?: boolean; avatarReady: boolean }>()
const emit = defineEmits<{ close: [] }>()

const route = useRoute()
const authStore = useAuthStore()

const navItems = [
  { name: 'Home', icon: House, path: '/' },
  { name: 'Library', icon: Library, path: '/library' },
  { name: 'Settings', icon: Settings, path: '/settings' },
  { name: 'Logs', icon: Terminal, path: '/logs', adminOnly: true },
]

const showUserModal = ref(false)
const userPfpUrl = computed(() => getUserPfpUrl(authStore.user?.pfp))
</script>

<template>
  <aside
    class="fixed left-0 top-[env(safe-area-inset-top)] bottom-[env(safe-area-inset-bottom)] h-auto flex flex-col bg-surface-container-low z-40 w-64 border-0 rounded-0 transition-transform duration-200 md:top-0 md:bottom-0"
    :class="props.open ? 'translate-x-0' : '-translate-x-full md:translate-x-0'"
  >
    <RouterLink
      to="/"
      class="p-8 flex flex-col gap-1 group cursor-pointer hover:opacity-80 transition-opacity"
      @click="emit('close')"
    >
      <span class="text-2xl font-bold tracking-tighter text-primary-container"> OHARA </span>
    </RouterLink>

    <nav class="flex-1 mt-4">
      <RouterLink
        v-for="item in navItems"
        v-show="!item.adminOnly || authStore.user?.role === 'admin'"
        :key="item.name"
        :to="item.path"
        class="sharp-focus flex items-center gap-4 border-l-4 px-6 py-4 transition-[background-color,color,border-color] duration-150"
        @click="emit('close')"
        :class="
          route.path === item.path
            ? 'border-primary-container bg-surface-container-high font-black text-primary-container'
            : 'border-transparent text-on-surface-variant hover:border-outline-variant/50 hover:bg-surface-container-high hover:text-primary'
        "
      >
        <component :is="item.icon" class="w-5 h-5" />
        <span class="uppercase tracking-tight text-sm">{{ item.name }}</span>
      </RouterLink>
    </nav>

    <div v-if="authStore.user?.role === 'admin'" class="px-4 pb-3">
      <RouterLink
        to="/admin/approvals"
        class="btn-secondary group w-full justify-between px-4 py-3.5 text-left text-xs font-bold uppercase tracking-tighter text-primary-container"
        @click="emit('close')"
      >
        <div class="flex items-center gap-3">
          <ShieldCheck class="w-4 h-4" />
          USER_APPROVALS
        </div>
        <span
          class="material-symbols-outlined text-lg transition-transform duration-150 group-hover:translate-x-0.5"
          aria-hidden="true"
        >
          chevron_right
        </span>
      </RouterLink>
    </div>

    <button
      type="button"
      class="group sharp-focus flex w-full items-center gap-3 border-t border-outline-variant/25 bg-surface-container p-4 text-left transition-colors duration-150 hover:bg-surface-container-high active:translate-y-px"
      @click="showUserModal = true"
    >
      <div
        class="w-10 h-10 bg-surface-container-highest flex items-center justify-center shrink-0 overflow-hidden"
      >
        <img
          v-if="(avatarReady || open) && authStore.user && userPfpUrl"
          fetchpriority="low"
          :src="userPfpUrl"
          class="w-full h-full object-cover grayscale brightness-75 contrast-125 transition-[filter] duration-150 group-hover:grayscale-0 group-hover:brightness-100"
          alt="User avatar"
        />
        <span v-else class="material-symbols-outlined text-primary-container">person</span>
      </div>
      <div class="flex-1 overflow-hidden">
        <div class="truncate font-bold text-[10px] text-on-surface uppercase tracking-widest">
          {{ authStore.user?.username || 'GUEST_USER' }}
        </div>
        <div class="text-[9px] text-secondary opacity-80 uppercase">
          {{ authStore.user?.role || 'CONNECTED' }}
        </div>
      </div>
      <span
        class="material-symbols-outlined text-base text-outline transition-[color,transform] duration-150 group-hover:translate-x-0.5 group-hover:text-primary"
        aria-hidden="true"
      >
        unfold_more
      </span>
    </button>

    <UserModal :open="showUserModal" @close="showUserModal = false" />
  </aside>
</template>
