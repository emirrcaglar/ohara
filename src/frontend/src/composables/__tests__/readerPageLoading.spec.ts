import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { useReaderPageLoading } from '../useReaderPageLoading'

function reader(initial = 0) {
  const current = ref(initial)
  const scroll = ref(false)
  const ready = ref(false)
  const wrapper = mount(
    defineComponent({
      setup: () => useReaderPageLoading(current, ref(20), scroll, ready, (n) => '/page/' + n),
      render: () => null,
    }),
  )
  return { current, scroll, ready, wrapper }
}

afterEach(() => vi.unstubAllGlobals())

it('waits for preferences, then assigns native scroll images once, including on resume', async () => {
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  const { scroll, ready, wrapper, current } = reader(8)
  expect(fetch).not.toHaveBeenCalled()
  scroll.value = ready.value = true
  await nextTick()
  expect([...wrapper.vm.scrollStarted]).toEqual([8, 9, 7])
  current.value = 14
  await nextTick()
  expect([...wrapper.vm.scrollStarted]).toEqual([8, 9, 7, 14])
  wrapper.vm.finishScrollPage(8)
  wrapper.vm.finishScrollPage(8)
  expect(wrapper.vm.scrollStarted.size).toBe(4)
  wrapper.vm.finishScrollPage(9)
  expect(wrapper.vm.scrollStarted.has(15)).toBe(true)
  expect(fetch).not.toHaveBeenCalled()
  wrapper.unmount()
})

it('bounds competing transfers, reuses pending pages and aborts on unmount', async () => {
  const signals: AbortSignal[] = []
  const finish: (() => void)[] = []
  const fetch = vi.fn((_url: string, options: RequestInit) => {
    signals.push(options.signal!)
    return new Promise((resolve) => finish.push(() => resolve({ ok: false })))
  })
  vi.stubGlobal('fetch', fetch)
  const { current, ready, wrapper } = reader()
  expect(fetch).not.toHaveBeenCalled()
  ready.value = true
  await nextTick()
  expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/page/0', '/page/1', '/page/2'])
  expect(fetch.mock.calls[0]?.[1].priority).toBe('high')
  current.value = 1
  await nextTick()
  expect(fetch).toHaveBeenCalledTimes(3)
  finish[0]!()
  await flushPromises()
  expect(wrapper.vm.getPageSrc(0)).toBe('/page/0')
  expect(fetch.mock.calls[3]?.[0]).toBe('/page/3')
  current.value = 17
  await nextTick()
  expect(signals.slice(0, 4).every((s) => s.aborted)).toBe(true)
  expect(fetch.mock.calls[4]?.[0]).toBe('/page/17')
  wrapper.unmount()
  expect(signals.every((s) => s.aborted)).toBe(true)
  finish[4]!()
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(7)
})
