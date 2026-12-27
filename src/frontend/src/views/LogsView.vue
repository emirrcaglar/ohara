<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue'
import { Download, Pause, Play, Trash2 } from 'lucide-vue-next'
import { createLogStream } from '../api/logs'
import type { LogEntry } from '../types/api'

const entries = ref<LogEntry[]>([])
const isStreaming = ref(false)
const logContainer = ref<HTMLElement | null>(null)
let eventSource: EventSource | null = null

const entryCount = computed(() => entries.value.length)

function formatTime(value: string): string {
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

function levelClass(level: string): string {
  switch (level) {
    case 'INFO':
      return 'text-fg-muted'
    case 'WARN':
      return 'text-accent font-bold'
    case 'ERR':
      return 'text-danger font-bold'
    case 'SYS':
      return 'text-success font-bold'
    default:
      return 'text-fg-subtle'
  }
}

async function scrollToBottom() {
  await nextTick()
  if (logContainer.value) {
    logContainer.value.scrollTop = logContainer.value.scrollHeight
  }
}

function startStream() {
  if (eventSource) return
  eventSource = createLogStream((entry) => {
    entries.value.push(entry)
    void scrollToBottom()
  })
  isStreaming.value = true
}

function stopStream() {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
  isStreaming.value = false
}

function toggleStream() {
  if (isStreaming.value) stopStream()
  else startStream()
}

function clearLogs() {
  entries.value = []
}

function exportCsv() {
  const rows = ['time,level,message']
  for (const e of entries.value) {
    const parsed = new Date(e.time)
    const time = Number.isNaN(parsed.getTime()) ? e.time : parsed.toISOString()
    const msg = e.message.replace(/"/g, '""')
    rows.push(`"${time}","${e.level}","${msg}"`)
  }
  const blob = new Blob([rows.join('\n')], { type: 'text/csv' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `ohara-logs-${Date.now()}.csv`
  a.click()
  URL.revokeObjectURL(url)
}

onMounted(() => {
  startStream()
})

onUnmounted(() => {
  stopStream()
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col px-4 py-6 md:px-8 md:py-8">
    <div class="mx-auto flex min-h-0 w-full max-w-6xl flex-1 flex-col gap-5">
      <header class="flex flex-wrap items-end justify-between gap-3 border-b-2 border-line-strong pb-4">
        <div>
          <p class="section-stamp mb-1">Telemetry</p>
          <div class="flex flex-wrap items-center gap-3">
            <h1 class="font-display text-2xl font-bold uppercase tracking-tight leading-none text-fg md:text-3xl">
              Server logs
            </h1>
            <span class="inline-flex items-center gap-1.5 rounded-[2px] border border-line-strong bg-surface px-2 py-0.5 font-mono text-[10px] font-bold uppercase tracking-wider text-fg-muted">
              <span
                class="h-1.5 w-1.5 rounded-full"
                :class="isStreaming ? 'led-online animate-pulse' : 'bg-fg-subtle'"
                aria-hidden="true"
              />
              {{ isStreaming ? 'LIVE' : 'PAUSED' }} · {{ entryCount }}
            </span>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn-secondary"
            :disabled="entryCount === 0"
            @click="clearLogs"
          >
            <Trash2 class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <span>Clear</span>
          </button>

          <button
            type="button"
            class="btn-secondary"
            :disabled="entryCount === 0"
            @click="exportCsv"
          >
            <Download class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <span>CSV</span>
          </button>

          <button type="button" class="btn-primary" @click="toggleStream">
            <Pause v-if="isStreaming" class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <Play v-else class="h-3.5 w-3.5" :stroke-width="2" aria-hidden="true" />
            <span>{{ isStreaming ? 'Pause' : 'Resume' }}</span>
          </button>
        </div>
      </header>

      <div class="press-frame flex min-h-0 flex-1 flex-col overflow-hidden">
        <div
          ref="logContainer"
          class="flex-1 overflow-y-auto p-4 font-mono text-xs leading-relaxed"
        >
          <div
            v-if="entries.length === 0"
            class="flex h-full items-center justify-center uppercase tracking-wider text-fg-subtle"
          >
            Waiting for log stream…
          </div>

          <div v-else class="space-y-0.5">
            <div
              v-for="(entry, index) in entries"
              :key="index"
              class="flex gap-3 rounded-[2px] px-2 py-1 transition-colors hover:bg-elevated"
              :class="entry.level === 'ERR' ? 'bg-danger-soft/70' : ''"
            >
              <span class="w-18 shrink-0 text-fg-subtle tabular-nums">
                {{ formatTime(entry.time) }}
              </span>
              <span class="w-12 shrink-0" :class="levelClass(entry.level)">
                {{ entry.level }}
              </span>
              <span
                class="min-w-0 break-words"
                :class="entry.level === 'ERR' ? 'text-danger' : 'text-fg'"
              >
                {{ entry.message }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
