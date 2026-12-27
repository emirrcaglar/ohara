<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { Check, ShieldCheck, X } from 'lucide-vue-next'
import { fetchJson } from '../api/client'

interface PendingUser {
  id: number
  username: string
  role: string
  createdAt: string
}

const pendingUsers = ref<PendingUser[]>([])
const isLoading = ref(true)
const actingUserId = ref<number | null>(null)
const actionError = ref('')

async function fetchPendingUsers() {
  isLoading.value = true
  actionError.value = ''
  try {
    const users = await fetchJson<PendingUser[] | null>('/api/admin/users/pending')
    pendingUsers.value = Array.isArray(users) ? users : []
  } catch (error) {
    console.error('Failed to fetch pending users:', error)
    actionError.value = 'Could not load pending registrations.'
    pendingUsers.value = []
  } finally {
    isLoading.value = false
  }
}

async function approveUser(id: number) {
  if (actingUserId.value !== null) return
  actingUserId.value = id
  actionError.value = ''
  try {
    await fetchJson(`/api/admin/users/${id}/approve`, { method: 'POST' })
    await fetchPendingUsers()
  } catch (error) {
    console.error('Failed to approve user:', error)
    actionError.value = 'Failed to approve user. Please try again.'
  } finally {
    actingUserId.value = null
  }
}

async function rejectUser(id: number) {
  if (actingUserId.value !== null) return
  actingUserId.value = id
  actionError.value = ''
  try {
    await fetchJson(`/api/admin/users/${id}/reject`, { method: 'POST' })
    await fetchPendingUsers()
  } catch (error) {
    console.error('Failed to reject user:', error)
    actionError.value = 'Failed to reject user. Please try again.'
  } finally {
    actingUserId.value = null
  }
}

onMounted(() => {
  void fetchPendingUsers()
})
</script>

<template>
  <main class="min-h-0 flex-1 overflow-y-auto px-4 py-6 md:px-8 md:py-8">
    <div class="mx-auto max-w-3xl space-y-6">
      <header class="border-b-2 border-line-strong pb-4">
        <p class="section-stamp mb-1">Access Control</p>
        <h1 class="font-display text-2xl font-bold uppercase tracking-tight leading-none text-fg md:text-3xl">
          Approvals
        </h1>
      </header>

      <div
        v-if="actionError"
        role="alert"
        class="rounded-[2px] border border-danger bg-danger-soft px-3.5 py-2.5 font-mono text-xs text-danger"
      >
        {{ actionError }}
      </div>

      <div class="press-frame overflow-hidden">
        <div
          v-if="isLoading"
          role="status"
          class="p-8 text-center font-mono text-xs uppercase tracking-wider text-fg-muted"
        >
          Loading pending requests…
        </div>

        <div v-else-if="pendingUsers.length === 0" class="px-6 py-12 text-center">
          <div
            class="mx-auto mb-3 flex h-10 w-10 items-center justify-center rounded-[2px] border border-line-strong bg-elevated text-fg-muted"
          >
            <ShieldCheck class="h-5 w-5" :stroke-width="2" aria-hidden="true" />
          </div>
          <p class="font-display text-sm font-bold uppercase text-fg">No pending approvals</p>
          <p class="mt-1 text-xs text-fg-muted">All registered accounts have been reviewed.</p>
        </div>

        <ul v-else class="divide-y divide-line">
          <li
            v-for="user in pendingUsers"
            :key="user.id"
            class="flex flex-wrap items-center justify-between gap-4 px-5 py-4"
          >
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <p class="truncate font-display text-base font-bold uppercase tracking-tight text-fg">
                  {{ user.username }}
                </p>
                <span
                  class="rounded-[2px] border border-line-strong bg-elevated px-1.5 py-0.5 font-mono text-[10px] font-bold uppercase text-fg-muted"
                >
                  {{ user.role }}
                </span>
              </div>
              <p class="mt-1 font-mono text-[11px] text-fg-subtle tabular-nums">
                {{ new Date(user.createdAt).toLocaleString() }}
              </p>
            </div>

            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="btn-primary py-1.5 text-xs"
                :disabled="actingUserId !== null"
                @click="approveUser(user.id)"
              >
                <Check class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
                <span>Approve</span>
              </button>
              <button
                type="button"
                class="btn-danger-outline py-1.5 text-xs"
                :disabled="actingUserId !== null"
                @click="rejectUser(user.id)"
              >
                <X class="h-3.5 w-3.5" :stroke-width="2.2" aria-hidden="true" />
                <span>Reject</span>
              </button>
            </div>
          </li>
        </ul>
      </div>
    </div>
  </main>
</template>
