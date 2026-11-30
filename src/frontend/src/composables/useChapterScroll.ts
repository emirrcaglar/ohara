import { computed, onBeforeUnmount, ref, type Ref } from 'vue'

export type ChapterDirection = 'previous' | 'next'

export function useChapterScroll(
  container: Ref<HTMLElement | null>,
  reversed: Ref<boolean>,
  available: (direction: ChapterDirection) => boolean,
  open: (direction: ChapterDirection) => void,
) {
  const edge = ref<'top' | 'bottom' | null>(null)
  const distance = ref(0)
  const threshold = 144
  const progress = computed(() => Math.min(distance.value / threshold, 1))
  const direction = computed<ChapterDirection>(() =>
    (edge.value === 'top') !== reversed.value ? 'previous' : 'next',
  )
  let timeout: ReturnType<typeof setTimeout> | undefined
  let touchY: number | undefined

  function reset() {
    clearTimeout(timeout)
    edge.value = null
    distance.value = 0
  }

  function advance(delta: number) {
    const el = container.value
    if (!el || !delta) return
    const boundary = delta < 0 ? 'top' : 'bottom'
    const atEdge =
      delta < 0 ? el.scrollTop <= 1 : el.scrollTop + el.clientHeight >= el.scrollHeight - 1
    if (!atEdge || boundary !== edge.value) reset()
    if (!atEdge) return
    edge.value = boundary
    if (!available(direction.value)) return reset()

    // Several wheel ticks (or one sustained pull) give the reader time to see the cue.
    distance.value += Math.min(36, Math.abs(delta))
    if (distance.value >= threshold) {
      open(direction.value)
      reset()
    } else {
      clearTimeout(timeout)
      timeout = setTimeout(reset, 850)
    }
  }

  function wheel(event: WheelEvent) {
    if (event.ctrlKey || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return reset()
    advance(event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? threshold : 1))
  }

  function touchStart(event: TouchEvent) {
    reset()
    touchY = event.touches.length === 1 ? event.touches[0]?.clientY : undefined
  }

  function touchMove(event: TouchEvent) {
    const y = event.touches.length === 1 ? event.touches[0]?.clientY : undefined
    if (touchY !== undefined && y !== undefined) advance(touchY - y)
    else reset()
    touchY = y
  }

  onBeforeUnmount(reset)
  return { edge, progress, direction, wheel, touchStart, touchMove, reset }
}
