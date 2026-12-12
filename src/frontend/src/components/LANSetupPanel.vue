<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ArrowUpRight, Check, Copy, FolderOpen, LoaderCircle, Play, Square } from 'lucide-vue-next'
import { createLANToken, lanBridge, lanBridgeHeaders } from '../api/lan'

interface SetupDetails {
  folder: string
  server: string
  url: string
  password: string
  error: string
  tokenSaved: boolean
  starting: boolean
  windows: boolean
}

const props = defineProps<{ website?: boolean }>()
const emit = defineEmits<{ launch: [] }>()
const websiteOrigin = window.location.origin
const controller = new AbortController()
const details = ref<SetupDetails>()
const folder = ref('')
const server = ref('')
const token = ref('')
const syncEnabled = ref(false)
const creatingToken = ref(false)
const error = ref('')
const connecting = ref(true)
const busy = ref(false)
const picking = ref(false)
const copied = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

const localLibraryURL = computed(() =>
  details.value?.url ? new URL('/login?local=1', details.value.url).href : '',
)

async function request(path: string, options: RequestInit = {}) {
  const response = await fetch((props.website ? lanBridge : './') + path, {
    credentials: 'omit',
    redirect: 'error',
    signal: controller.signal,
    ...options,
    headers: props.website ? lanBridgeHeaders : undefined,
  })
  if (!response.ok)
    throw new Error((await response.text()).trim() || 'Ohara could not complete the request.')
  return response
}

async function refresh(connectUntil = 0) {
  clearTimeout(timer)
  try {
    const response = await request('details', {
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(2000)]),
    })
    const previous = details.value
    details.value = (await response.json()) as SetupDetails
    if (!previous || details.value.folder !== previous.folder) folder.value = details.value.folder
    if (!previous || details.value.server !== previous.server) {
      server.value = details.value.server
      syncEnabled.value = !!details.value.server
    }
    if (details.value.url !== previous?.url) copied.value = false
    error.value = details.value.error
    connecting.value = false
    if (details.value.starting) timer = setTimeout(() => void refresh(), 750)
  } catch {
    if (controller.signal.aborted) return
    if (Date.now() < connectUntil) {
      timer = setTimeout(() => void refresh(connectUntil), 750)
      return
    }
    connecting.value = false
    details.value = undefined
    error.value = props.website
      ? 'Couldn’t connect to Ohara on this PC.'
      : 'Couldn’t reach sharing setup. Reopen Ohara on this PC and try again.'
  }
}

function connect() {
  connecting.value = true
  error.value = ''
  void refresh(Date.now() + (props.website ? 12000 : 0))
}

function launchAgain() {
  emit('launch')
  connect()
}

async function chooseFolder() {
  picking.value = true
  error.value = ''
  try {
    const selected = (await (await request('choose', { method: 'POST' })).json()) as string
    if (selected) folder.value = selected
  } catch (err) {
    if (!controller.signal.aborted) error.value = (err as Error).message
  } finally {
    picking.value = false
  }
}

async function updateSharing(start: boolean) {
  busy.value = true
  error.value = ''
  try {
    const body = start
      ? new URLSearchParams({
          folder: folder.value,
          server: syncEnabled.value ? (props.website ? websiteOrigin : server.value) : '',
          token: syncEnabled.value ? token.value : '',
        })
      : undefined
    await request(start ? 'start' : 'stop', { method: 'POST', body })
    await refresh()
    if (!error.value) token.value = ''
  } catch (err) {
    if (!controller.signal.aborted) error.value = (err as Error).message
  } finally {
    busy.value = false
  }
}

async function prepareSyncToken() {
  creatingToken.value = true
  error.value = ''
  try {
    token.value = (await createLANToken(controller.signal)).token
  } catch {
    if (!controller.signal.aborted)
      error.value = 'Couldn’t create a sync token. Try again or share without syncing.'
  } finally {
    creatingToken.value = false
  }
}

async function copyAddress() {
  if (!details.value?.url) return
  try {
    await navigator.clipboard.writeText(details.value.url)
    copied.value = true
  } catch {
    document.querySelector<HTMLInputElement>('#lan-reader-address')?.select()
  }
}

onMounted(connect)
onBeforeUnmount(() => {
  clearTimeout(timer)
  controller.abort()
})
</script>

<template>
  <div class="space-y-4">
    <p
      v-if="error"
      role="alert"
      class="border-l-4 border-error bg-error-container p-3 text-sm text-on-error-container"
    >
      {{ error }}
    </p>

    <div v-if="connecting || details?.starting" class="space-y-4">
      <p role="status" class="flex items-center gap-3 text-sm text-on-surface-variant">
        <LoaderCircle class="h-4 w-4 shrink-0 animate-spin text-primary" aria-hidden="true" />
        {{ connecting ? 'Connecting to Ohara on this PC…' : 'Scanning your manga folder…' }}
      </p>
      <p v-if="connecting && website" class="text-sm text-on-surface-variant">
        If your browser asks, let it open Ohara and allow local network access. Then you can choose
        what to share here.
      </p>
      <p v-else-if="details?.starting" class="text-sm text-on-surface-variant">
        Ohara is looking for CBZs in this folder and its subfolders. Your files stay where they are.
      </p>
      <button
        v-if="details?.starting"
        type="button"
        class="btn-secondary px-4 py-2 text-xs font-bold uppercase tracking-wider"
        :disabled="busy"
        @click="updateSharing(false)"
      >
        Cancel
      </button>
    </div>
    <div v-else-if="!details && website" class="space-y-4">
      <p class="text-sm text-on-surface-variant">
        Setup runs on the Windows PC that has the manga. If this is your first time, download and
        run Ohara once, then try opening it again.
      </p>
      <div class="flex flex-wrap gap-2.5">
        <button
          type="button"
          class="btn-primary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
          @click="launchAgain"
        >
          Open Ohara again
        </button>
        <a
          href="/downloads/ohara-lan.exe"
          class="btn-secondary px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
        >
          Download for Windows
        </a>
      </div>
    </div>
    <div v-else-if="details?.url" class="space-y-4">
      <p role="status" class="text-sm text-on-surface-variant">
        Sharing <strong class="wrap-anywhere text-on-surface">{{ details.folder }}</strong
        >. Keep this PC awake and Ohara running while you read. You can close this setup window.
      </p>
      <div class="space-y-3">
        <a
          :href="localLibraryURL"
          target="_blank"
          rel="noopener noreferrer"
          class="btn-primary px-4 py-3 text-xs font-bold uppercase tracking-wider"
        >
          Read on this PC <ArrowUpRight class="h-4 w-4" aria-hidden="true" />
        </a>
        <p class="text-sm text-on-surface-variant">
          If asked to sign in, use <strong class="text-on-surface">reader</strong> and this
          password. It’s separate from your regular Ohara login.
        </p>
        <label class="block space-y-1">
          <span class="text-xs font-bold text-secondary">Local reader password</span>
          <input
            :value="details.password"
            readonly
            class="sharp-focus w-full bg-surface-container-highest p-3 font-mono text-sm text-on-surface"
            @focus="($event.target as HTMLInputElement).select()"
          />
        </label>
      </div>
      <details class="border border-outline-variant/30 bg-surface-container p-3 text-sm">
        <summary
          class="cursor-pointer text-xs font-bold uppercase tracking-wider text-on-surface transition-colors hover:text-primary"
        >
          Read on another device
        </summary>
        <p class="my-2 text-on-surface-variant">
          On the same Wi-Fi or wired network, open this address and use the same reader login.
        </p>
        <div class="flex gap-2">
          <input
            id="lan-reader-address"
            aria-label="PC library address"
            :value="details.url"
            readonly
            class="sharp-focus min-w-0 flex-1 bg-surface-container-highest p-3 font-mono text-sm text-on-surface"
            @focus="($event.target as HTMLInputElement).select()"
          />
          <button
            type="button"
            class="btn-secondary px-3.5 text-xs font-bold uppercase tracking-wider"
            :class="copied ? 'border-primary-container text-primary-container' : ''"
            @click="copyAddress"
          >
            <Check v-if="copied" class="h-4 w-4" aria-hidden="true" />
            <Copy v-else class="h-4 w-4" aria-hidden="true" />
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
        </div>
      </details>
      <p class="text-sm text-on-surface-variant">
        {{
          details.server
            ? 'Reading progress is set to sync. Chapters will appear on your Ohara Home after they sync.'
            : 'Reading progress is saved on this PC.'
        }}
      </p>
      <button
        type="button"
        class="btn-danger-outline px-4 py-2.5 text-xs font-bold uppercase tracking-wider"
        :disabled="busy"
        @click="updateSharing(false)"
      >
        <Square class="h-3.5 w-3.5" aria-hidden="true" /> Stop sharing
      </button>
    </div>
    <form v-else-if="details" class="space-y-4" @submit.prevent="updateSharing(true)">
      <p class="text-sm text-on-surface-variant">
        Choose where you keep your CBZs. Ohara will scan that folder and its subfolders, then give
        you a link to read here or on another device at home. Your manga files stay on this PC.
      </p>
      <div>
        <label
          for="lan-folder"
          class="mb-1 block text-xs font-bold uppercase tracking-widest text-secondary"
          >Manga folder</label
        >
        <div class="flex flex-wrap gap-2">
          <input
            id="lan-folder"
            v-model="folder"
            required
            class="sharp-focus min-w-40 flex-1 bg-surface-container-highest p-3 font-mono text-sm"
          />
          <button
            v-if="details.windows"
            type="button"
            class="btn-secondary min-h-11 px-3.5 text-xs font-bold uppercase tracking-wider"
            :disabled="picking || busy"
            @click="chooseFolder"
          >
            <FolderOpen class="h-4 w-4" aria-hidden="true" />
            {{ picking ? 'Waiting for folder…' : 'Choose folder…' }}
          </button>
        </div>
      </div>
      <section class="space-y-2 bg-surface-container p-3 text-sm">
        <label class="flex items-center gap-2 font-semibold">
          <input v-model="syncEnabled" type="checkbox" class="accent-primary" />
          Sync my reading progress
        </label>
        <p class="text-on-surface-variant">
          Optional. Share reading activity, including chapter names and where you stopped, with your
          Ohara account. This adds those chapters to your Ohara Home.
        </p>
        <label v-if="syncEnabled && !website" class="block">
          <span class="mb-1 block text-xs font-bold uppercase tracking-widest text-secondary"
            >Hosted Ohara address</span
          >
          <input
            v-model="server"
            type="url"
            class="sharp-focus w-full bg-surface-container-highest p-3 font-mono"
            placeholder="https://ohara.example.com"
            required
          />
        </label>
        <label v-if="syncEnabled" class="block">
          <span class="mb-1 block text-xs font-bold uppercase tracking-widest text-secondary"
            >Sync token</span
          >
          <input
            v-model="token"
            type="password"
            class="sharp-focus w-full bg-surface-container-highest p-3 font-mono"
            :placeholder="
              details.tokenSaved
                ? 'Saved token (leave blank to keep it)'
                : 'Token from Ohara Settings'
            "
            :required="!details.tokenSaved"
          />
        </label>
        <div v-if="syncEnabled && website && !details.tokenSaved && !token" class="space-y-1">
          <button
            type="button"
            class="font-semibold text-primary underline disabled:opacity-50"
            :disabled="creatingToken"
            @click="prepareSyncToken"
          >
            {{ creatingToken ? 'Creating token…' : 'Create a sync token' }}
          </button>
          <p class="text-xs text-on-surface-variant">
            This replaces any existing sync token for your account.
          </p>
        </div>
      </section>
      <button
        type="submit"
        class="btn-primary px-5 py-3 text-xs font-bold uppercase tracking-wider"
        :disabled="busy || picking || creatingToken"
      >
        <Play class="h-4 w-4" aria-hidden="true" /> Start sharing
      </button>
    </form>
  </div>
</template>
