// Executed by Playwright in the production reader document.
async ({scroll, pages, dwell, interval}) => {
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms))
  const frame = () => new Promise(requestAnimationFrame)
  const now = () => performance.now()
  const query = key => Number(new URL(location.href).searchParams.get(key))
  const image = n => document.querySelector(scroll
    ? '[data-page="' + n + '"] img'
    : 'img[fetchpriority="high"][alt="Page ' + (n+1) + '"]')
  const events = []
  async function visible(kind, chapter, n, start) {
    const until = now() + 90000
    while (now() < until) {
      const img = image(n)
      if (img && query('manga') === chapter && img.complete && img.naturalWidth === 1200) {
        const box = img.getBoundingClientRect()
        const hit = document.elementFromPoint(box.x + box.width/2, box.y + box.height/2)
        if (box.width && hit === img) {
          const ready = now()
          await img.decode()
          const decoded = now()
          await frame()
          await frame()
          if (img !== image(n)) continue
          const end = now()
          events.push({kind, chapter, n, start, ready, decoded, end, ms:end-start})
          return
        }
      }
      await frame()
    }
    throw Error('Reader timeout ' + kind + ' ' + location.href + ' ' + image(n)?.outerHTML)
  }
  function turn(n) {
    if (scroll) image(n).parentElement.scrollIntoView({block:'start', behavior:'instant'})
    else window.dispatchEvent(new KeyboardEvent('keydown', {key:'ArrowRight'}))
  }
  await visible('first', 1, 0, 0)
  for (let n=1; n<pages-3; ++n) {
    await pause(dwell)
    const start = now()
    turn(n)
    await visible('turn', 1, n, start)
  }
  await pause(dwell)
  const burst = now()
  for (let n=pages-3; n<pages; ++n) {
    if (n>pages-3) await pause(interval)
    turn(n)
  }
  const last = now()
  await visible('rapid', 1, pages-1, burst)
  events.at(-1).lastInputMs = events.at(-1).end - last
  await pause(dwell)
  const start = now()
  if (scroll) {
    const el = image(pages-1).parentElement.parentElement
    for (let i=0;i<4;i++) el.dispatchEvent(new WheelEvent('wheel',{deltaY:80}))
  } else document.querySelector('[aria-label="Next chapter"]').click()
  await visible('switch', 2, 0, start)
  return events
}
