<script lang="ts">
import { ref } from 'vue'

const activeMenuId = ref<symbol | null>(null)
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, watch } from 'vue'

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
    ? { top: rect.bottom + 4, right: window.innerWidth - rect.right }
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
      class="group/dots flex h-8 w-8 items-center justify-center border backdrop-blur-md transition-[background-color,border-color,color,transform] duration-150 ease-out active:translate-y-px focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      :class="
        isOpen
          ? 'border-primary-container bg-surface-container-lowest text-primary-container'
          : 'border-outline-variant/45 bg-surface-container-lowest/80 text-on-surface hover:border-primary/70 hover:bg-surface-container-lowest hover:text-primary'
      "
      :aria-label="label"
      aria-haspopup="menu"
      :aria-expanded="isOpen"
      @click.stop="toggle"
      @keydown="handleTriggerKeydown"
    >
      <span
        class="flex flex-col items-center justify-center transition-transform duration-150 ease-out"
        :class="isOpen ? 'rotate-90 gap-[3px]' : 'gap-[3px] group-hover/dots:gap-[3.5px]'"
        aria-hidden="true"
      >
        <span
          class="block h-[3px] w-[3px] transition-colors duration-150"
          :class="isOpen ? 'bg-primary-container' : 'bg-current'"
        ></span>
        <span
          class="block h-[3px] w-[3px] transition-colors duration-150"
          :class="isOpen ? 'bg-primary-container' : 'bg-current'"
        ></span>
        <span
          class="block h-[3px] w-[3px] transition-colors duration-150"
          :class="isOpen ? 'bg-primary-container' : 'bg-current'"
        ></span>
      </span>
    </button>

    <Transition name="menu-pop">
      <div
        v-if="isOpen"
        ref="menuRef"
        role="menu"
        :aria-label="label"
        class="absolute right-0 top-[calc(100%+4px)] z-30 min-w-40 border border-outline-variant/55 border-t-2 border-t-primary-container bg-surface-container-lowest/95 p-1 shadow-[0_14px_32px_rgba(0,0,0,0.45)] backdrop-blur-md"
        @click.stop
        @keydown="handleMenuKeydown"
      >
        <template v-for="(item, index) in props.items" :key="item.id">
          <div
            v-if="item.danger && index > 0"
            class="my-1 border-t border-outline-variant/25"
            role="separator"
          ></div>
          <button
            type="button"
            role="menuitem"
            class="flex min-h-9 w-full items-center gap-2.5 border-l-2 border-transparent px-2.5 py-2 text-left text-[11px] font-bold uppercase tracking-[0.14em] transition-[background-color,border-color,color] duration-120 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
            :class="
              item.danger
                ? 'text-error hover:border-l-error hover:bg-error-container/75 hover:text-on-error-container focus-visible:border-l-error focus-visible:bg-error-container/75 focus-visible:text-on-error-container'
                : 'text-on-surface hover:border-l-primary-container hover:bg-surface-container-high hover:text-primary focus-visible:border-l-primary-container focus-visible:bg-surface-container-high focus-visible:text-primary'
            "
            @click="handleSelect(item.id)"
          >
            <span class="material-symbols-outlined text-[16px] leading-none" aria-hidden="true">{{
              item.icon
            }}</span>
            <span>{{ item.label }}</span>
          </button>
        </template>
      </div>
    </Transition>
  </div>
</template>
