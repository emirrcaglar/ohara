<script setup lang="ts">
import { computed } from 'vue'
import type { MediaFormat } from '../../types/api'

const props = withDefaults(
  defineProps<{
    format: MediaFormat
    size?: 'xs' | 'sm'
  }>(),
  { size: 'xs' },
)

const label = computed(() => props.format.toUpperCase())

const stampClasses = computed(() => {
  switch (props.format) {
    case 'epub':
      return 'border-accent bg-accent text-accent-fg'
    case 'pdf':
      return 'border-line-strong bg-surface/95 text-fg'
    default:
      return 'border-white/20 bg-black/80 text-white/90'
  }
})

const sizeClasses = computed(() =>
  props.size === 'sm' ? 'px-2 py-0.5 text-[10px]' : 'px-1.5 py-0.5 text-[9px]',
)
</script>

<template>
  <span
    class="inline-flex shrink-0 items-center justify-center rounded-[1px] border font-mono font-bold uppercase leading-none tracking-[0.12em] shadow-[1px_1px_0_rgba(0,0,0,0.45)]"
    :class="[stampClasses, sizeClasses]"
  >
    {{ label }}
  </span>
</template>
