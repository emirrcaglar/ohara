<script lang="ts">
import { ref } from 'vue'

const activeMenuId = ref<symbol | null>(null)
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, watch } from 'vue'
import { CloudUpload, FolderInput, MoreHorizontal, Pencil, Trash2, Circle } from 'lucide-vue-next'

export interface ActionMenuItem {
  id: string
  label: string
  icon: string
  danger?: boolean
}

export interface ActionMenuAnchor {
  top: number
  right: number
}

const props = defineProps<{
  label: string
  items: ActionMenuItem[]
}>()

const emit = defineEmits<{
  select: [id: string, anchor: ActionMenuAnchor]
  openChange: [open: boolean]
}>()

const menuId = Symbol('action-menu')
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)

const isOpen = computed(() => activeMenuId.value === menuId)

watch(isOpen, (open) => {
  emit('openChange', open)
})

function resolveIcon(name: string) {
  switch (name) {
    case 'edit':
    case 'pencil':
      return Pencil
    case 'drive_file_move':
    case 'move':
      return FolderInput
    case 'delete':
    case 'trash':
      return Trash2
    case 'cloud_upload':
    case 'upload':
      return CloudUpload
    default:
      return Circle
  }
}

function close(restoreFocus = false) {
  if (activeMenuId.value !== menuId) return
  activeMenuId.value = null
  if (restoreFocus) {
    triggerRef.value?.focus()
  }
}

function toggle() {
  if (isOpen.value) {
    activeMenuId.value = null
    return
  }
  activeMenuId.value = menuId
}

async function openAndFocus(edge: 'first' | 'last') {
  activeMenuId.value = menuId
  await nextTick()
  const buttons = getMenuItemButtons()
  if (!buttons.length) return
  const target = edge === 'first' ? buttons[0] : buttons[buttons.length - 1]
  target?.focus()
}

function getMenuItemButtons(): HTMLButtonElement[] {
  if (!menuRef.value) return []
  return Array.from(menuRef.value.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'))
}

function handleTriggerKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    void openAndFocus('first')
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    void openAndFocus('last')
  }
}

function handleMenuKeydown(event: KeyboardEvent) {
  const buttons = getMenuItemButtons()
  if (!buttons.length) return
  const index = buttons.indexOf(document.activeElement as HTMLButtonElement)

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    buttons[(index + 1) % buttons.length]?.focus()
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    buttons[(index - 1 + buttons.length) % buttons.length]?.focus()
  } else if (event.key === 'Home') {
    event.preventDefault()
    buttons[0]?.focus()
  } else if (event.key === 'End') {
    event.preventDefault()
    buttons[buttons.length - 1]?.focus()
  } else if (event.key === 'Tab') {
    close(false)
  }
}

function handleSelect(id: string) {
  const rect = triggerRef.value?.getBoundingClientRect()
  const anchor: ActionMenuAnchor = rect
    ? { top: rect.bottom + 6, right: window.innerWidth - rect.right }
    : { top: 16, right: 16 }
  close(false)
  emit('select', id, anchor)
}

function handleOutsidePointerDown(event: PointerEvent) {
  if (!isOpen.value) return
  if (!rootRef.value?.contains(event.target as Node)) {
    close(false)
  }
}

function handleGlobalKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && isOpen.value) {
    event.preventDefault()
    event.stopPropagation()
    close(true)
  }
}

onMounted(() => {
  window.addEventListener('pointerdown', handleOutsidePointerDown)
  window.addEventListener('keydown', handleGlobalKeydown)
})

onBeforeUnmount(() => {
  if (activeMenuId.value === menuId) {
    activeMenuId.value = null
  }
  window.removeEventListener('pointerdown', handleOutsidePointerDown)
  window.removeEventListener('keydown', handleGlobalKeydown)
})
</script>

<template>
  <div ref="rootRef" class="relative" @click.stop>
    <button
      ref="triggerRef"
      type="button"
      class="focus-ring flex h-8 w-8 items-center justify-center rounded-[2px] border transition-colors"
      :class="
        isOpen
          ? 'border-accent bg-accent text-accent-fg'
          : 'border-line-strong bg-surface/95 text-fg hover:border-accent hover:text-accent'
      "
      :aria-label="label"
      aria-haspopup="menu"
      :aria-expanded="isOpen"
      @click.stop="toggle"
      @keydown="handleTriggerKeydown"
    >
      <MoreHorizontal class="h-4 w-4" :stroke-width="2" aria-hidden="true" />
    </button>

    <Transition name="menu-pop">
      <div
        v-if="isOpen"
        ref="menuRef"
        role="menu"
        :aria-label="label"
        class="press-frame absolute right-0 top-[calc(100%+6px)] z-30 min-w-40 p-1"
        @click.stop
        @keydown="handleMenuKeydown"
      >
        <template v-for="(item, index) in props.items" :key="item.id">
          <div
            v-if="item.danger && index > 0"
            class="my-1 border-t border-line"
            role="separator"
          />
          <button
            type="button"
            role="menuitem"
            class="focus-ring flex min-h-8 w-full items-center gap-2 rounded-[2px] px-2.5 py-1.5 text-left font-mono text-xs font-semibold uppercase tracking-wider transition-colors"
            :class="
              item.danger
                ? 'text-danger hover:bg-danger-soft focus-visible:bg-danger-soft'
                : 'text-fg hover:bg-elevated hover:text-accent focus-visible:bg-elevated'
            "
            @click="handleSelect(item.id)"
          >
            <component
              :is="resolveIcon(item.icon)"
              class="h-3.5 w-3.5 shrink-0"
              :stroke-width="2"
              aria-hidden="true"
            />
            <span>{{ item.label }}</span>
          </button>
        </template>
      </div>
    </Transition>
  </div>
</template>
