import { test, expect, type Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'

const SAMPLE_COVER_SVG = (label: string, accent: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" width="400" height="600" viewBox="0 0 400 600">
    <rect width="400" height="600" fill="#18181b"/>
    <rect x="24" y="24" width="352" height="552" fill="none" stroke="${accent}" stroke-width="2" opacity="0.45"/>
    <text x="200" y="290" fill="#f4f4f5" font-family="sans-serif" font-size="24" font-weight="600" text-anchor="middle">${label}</text>
    <text x="200" y="325" fill="${accent}" font-family="monospace" font-size="14" text-anchor="middle">OHARA CBZ</text>
  </svg>`

const SAMPLE_PAGE_SVG = (pageNum: number) =>
  `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="1300" viewBox="0 0 900 1300">
    <rect width="900" height="1300" fill="#f7f6f2"/>
    <rect x="44" y="44" width="812" height="560" fill="#1c1c1e" rx="4"/>
    <rect x="44" y="636" width="390" height="610" fill="#27272a" rx="4"/>
    <rect x="466" y="636" width="390" height="610" fill="#18181b" rx="4"/>
    <text x="450" y="340" fill="#e59a54" font-family="monospace" font-size="52" text-anchor="middle">PAGE ${pageNum}</text>
  </svg>`

interface MockState {
  authenticated: boolean
  role: 'admin' | 'user'
  lan: boolean
  preferences: Record<string, string>
  folders: Array<{ id: number; parentId: number | null; name: string; objectCount: number }>
  manga: Array<Record<string, unknown>>
  devices: Array<{
    id: number
    name: string
    online: boolean
    chapterCount: number
    lastSeenAt: string | null
    createdAt: string
  }>
  pendingUsers: Array<{ id: number; username: string; role: string; createdAt: string }>
  progressUpdates: Array<{ id: number; page: number }>
  hiddenIds: number[]
  pendingUploads: Array<Record<string, unknown>>
  uploadedMangaIds: number[]
}

function createInitialState(): MockState {
  return {
    authenticated: true,
    role: 'admin',
    lan: false,
    preferences: {
      'reader.scrollReadingForManga': 'false',
      'reader.rightToLeftSwipeForManga': 'false',
    },
    folders: [
      { id: 10, parentId: null, name: 'Vagabond', objectCount: 2 },
      { id: 11, parentId: null, name: 'Blame!', objectCount: 1 },
      { id: -20, parentId: null, name: 'Desktop PC — Seinen', objectCount: 1 },
    ],
    manga: [
      {
        id: 1,
        folderId: 10,
        title: 'Vagabond Ch. 001',
        seriesTitle: 'Vagabond',
        fileName: 'Vagabond v01 c001.cbz',
        path: '/manga/vagabond/c001.cbz',
        pageCount: 24,
        currentPage: 11,
        fileExtension: '.cbz',
        updatedAt: '2026-12-26T22:00:00Z',
        online: true,
        metadata: {
          volume: { start: { whole: 1, decimal: null }, end: null },
          chapter: { start: { whole: 1, decimal: null }, end: null },
          group: 'Viz',
          source: 'Digital',
          language: 'EN',
          revision: null,
          isOneshot: false,
          edition: '',
        },
        parserVersion: '1',
      },
      {
        id: 2,
        folderId: 10,
        title: 'Vagabond Ch. 002',
        seriesTitle: 'Vagabond',
        fileName: 'Vagabond v01 c002.cbz',
        path: '/manga/vagabond/c002.cbz',
        pageCount: 20,
        currentPage: 19,
        fileExtension: '.cbz',
        updatedAt: '2026-12-25T18:30:00Z',
        online: true,
        metadata: {
          volume: { start: { whole: 1, decimal: null }, end: null },
          chapter: { start: { whole: 2, decimal: null }, end: null },
          group: 'Viz',
          source: 'Digital',
          language: 'EN',
          revision: null,
          isOneshot: false,
          edition: '',
        },
        parserVersion: '1',
      },
      {
        id: 3,
        folderId: null,
        title: 'Chainsaw Man Ch. 098',
        seriesTitle: 'Chainsaw Man',
        fileName: 'Chainsaw Man c098.cbz',
        path: '/manga/csm-098.cbz',
        pageCount: 32,
        currentPage: 4,
        fileExtension: '.cbz',
        updatedAt: '2026-12-24T12:00:00Z',
        online: true,
        metadata: {
          volume: null,
          chapter: { start: { whole: 98, decimal: null }, end: null },
          group: 'MangaPlus',
          source: 'Web',
          language: 'EN',
          revision: null,
          isOneshot: false,
          edition: '',
        },
        parserVersion: '1',
      },
      {
        id: -101,
        folderId: -20,
        title: 'Berserk Ch. 001',
        seriesTitle: 'Berserk',
        fileName: 'Berserk v01 c001.cbz',
        path: 'D:/Manga/Berserk/c001.cbz',
        pageCount: 40,
        currentPage: 8,
        fileExtension: '.cbz',
        updatedAt: '2026-12-23T09:00:00Z',
        deviceId: 5,
        deviceName: 'Home Workstation',
        online: false,
        metadata: {
          volume: { start: { whole: 1, decimal: null }, end: null },
          chapter: { start: { whole: 1, decimal: null }, end: null },
          group: 'Dark Horse',
          source: 'Digital',
          language: 'EN',
          revision: null,
          isOneshot: false,
          edition: '',
        },
        parserVersion: '1',
      },
    ],
    devices: [
      {
        id: 4,
        name: 'Living Room PC',
        online: true,
        chapterCount: 18,
        lastSeenAt: '2026-12-27T01:00:00Z',
        createdAt: '2026-11-01T10:00:00Z',
      },
      {
        id: 5,
        name: 'Home Workstation',
        online: false,
        chapterCount: 1,
        lastSeenAt: '2026-12-23T09:00:00Z',
        createdAt: '2026-10-15T10:00:00Z',
      },
    ],
    pendingUsers: [
      { id: 42, username: 'nami', role: 'user', createdAt: '2026-12-26T15:20:00Z' },
    ],
    progressUpdates: [],
    hiddenIds: [],
    pendingUploads: [],
    uploadedMangaIds: [],
  }
}

async function setupMocks(page: Page, state: MockState) {
  await page.route('http://127.0.0.1:8786/**', (route) => route.abort())

  await page.route(/^https?:\/\/[^/]+\/api(\/|$)/, async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const pathname = url.pathname
    const method = req.method()

    if (pathname === '/api/auth/me') {
      if (!state.authenticated) {
        return route.fulfill({ status: 401, contentType: 'application/json', body: JSON.stringify({ error: 'Unauthorized' }) })
      }
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          id: 1,
          username: state.lan ? 'reader' : 'emir',
          role: state.role,
          isApproved: true,
          pfp: 0,
          lan: state.lan,
        }),
      })
    }

    if (pathname === '/api/auth/login' && method === 'POST') {
      state.authenticated = true
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true }) })
    }

    if (pathname === '/api/auth/logout' && method === 'POST') {
      state.authenticated = false
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true }) })
    }

    if (pathname === '/api/manga' && method === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ items: state.manga, total: state.manga.length }),
      })
    }

    const coverMatch = pathname.match(/^\/api\/manga\/(-?\d+)\/cover$/)
    if (coverMatch) {
      const id = Number(coverMatch[1])
      const item = state.manga.find((m) => m.id === id)
      return route.fulfill({
        status: 200,
        contentType: 'image/svg+xml',
        body: SAMPLE_COVER_SVG(String(item?.seriesTitle ?? 'Manga'), id < 0 ? '#71717a' : '#e59a54'),
      })
    }

    const pageMatch = pathname.match(/^\/api\/manga\/(-?\d+)\/page\/(\d+)$/)
    if (pageMatch) {
      return route.fulfill({
        status: 200,
        contentType: 'image/svg+xml',
        body: SAMPLE_PAGE_SVG(Number(pageMatch[2]) + 1),
      })
    }

    const infoMatch = pathname.match(/^\/api\/manga\/(-?\d+)\/info$/)
    if (infoMatch) {
      const id = Number(infoMatch[1])
      const item = state.manga.find((m) => m.id === id) ?? state.manga[0]
      const pageCount = Number(item.pageCount)
      const siblings = state.manga
        .filter((m) => m.folderId === item.folderId)
        .map((m) => ({
          id: m.id,
          title: m.title,
          fileName: m.fileName,
          metadata: m.metadata,
          pageCount: m.pageCount,
        }))
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          ...item,
          chapters: siblings,
          pages: Array.from({ length: pageCount }, (_, i) => ({
            index: i,
            name: `${String(i + 1).padStart(3, '0')}.png`,
            width: 900,
            height: 1300,
          })),
        }),
      })
    }

    const progressMatch = pathname.match(/^\/api\/manga\/(-?\d+)\/progress\/(\d+)$/)
    if (progressMatch && method === 'POST') {
      const id = Number(progressMatch[1])
      const p = Number(progressMatch[2])
      state.progressUpdates.push({ id, page: p })
      const item = state.manga.find((m) => m.id === id)
      if (item) item.currentPage = p
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true }) })
    }

    const hideMatch = pathname.match(/^\/api\/manga\/(-?\d+)\/history$/)
    if (hideMatch && method === 'DELETE') {
      const id = Number(hideMatch[1])
      state.hiddenIds.push(id)
      const item = state.manga.find((m) => m.id === id)
      if (item) item.hiddenFromHome = true
      return route.fulfill({ status: 204, body: '' })
    }

    if (pathname === '/api/lan/history' && method === 'GET') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([]) })
    }

    if (pathname === '/api/folder/all' && method === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ items: state.folders, path: [] }),
      })
    }

    if (pathname === '/api/folder' && method === 'GET') {
      const parentIdParam = url.searchParams.get('parentId')
      const parentId = parentIdParam ? Number(parentIdParam) : null
      const items = state.folders.filter((f) => f.parentId === parentId)
      const current = parentId ? state.folders.find((f) => f.id === parentId) : null
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ items, path: current ? [current] : [] }),
      })
    }

    if (pathname === '/api/folder' && method === 'POST') {
      const body = req.postDataJSON() as { name: string; parentId: number | null }
      const created = { id: 100 + state.folders.length, parentId: body.parentId ?? null, name: body.name, objectCount: 0 }
      state.folders.push(created)
      return route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify(created) })
    }

    if (pathname === '/api/uploads/pending' || pathname === '/api/uploads') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ uploads: state.pendingUploads }) })
    }

    const cancelUploadMatch = pathname.match(/^\/api\/uploads\/([^/]+)$/)
    if (cancelUploadMatch && method === 'DELETE') {
      const id = cancelUploadMatch[1]
      state.pendingUploads = state.pendingUploads.filter((u) => u.uploadId !== id)
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true }) })
    }

    if (pathname === '/api/preferences' && method === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ preferences: state.preferences }),
      })
    }

    const prefMatch = pathname.match(/^\/api\/preferences\/(.+)$/)
    if (prefMatch && method === 'PUT') {
      const key = decodeURIComponent(prefMatch[1])
      const body = req.postDataJSON() as { value: string }
      state.preferences[key] = body.value
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ key, value: body.value }) })
    }

    if (pathname === '/api/devices' && method === 'GET') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(state.devices) })
    }

    if (pathname === '/api/devices' && method === 'POST') {
      const body = req.postDataJSON() as { name: string }
      const dev = {
        id: 20 + state.devices.length,
        name: body.name,
        online: false,
        chapterCount: 0,
        lastSeenAt: null,
        createdAt: '2026-12-27T01:00:00Z',
      }
      state.devices.push(dev)
      return route.fulfill({
        status: 201,
        contentType: 'application/json',
        body: JSON.stringify({ device: dev, token: 'ohr_test_token_1234567890' }),
      })
    }

    if (pathname === '/api/devices/events') {
      return route.fulfill({
        status: 200,
        headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
        body: 'event: ready\ndata: {}\n\n',
      })
    }

    const pairInfoMatch = pathname.match(/^\/api\/devices\/pair\/([^/]+)\/info$/)
    if (pairInfoMatch && method === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ code: pairInfoMatch[1], name: 'Gaming PC', status: 'pending' }),
      })
    }

    const pairApproveMatch = pathname.match(/^\/api\/devices\/pair\/([^/]+)\/approve$/)
    if (pairApproveMatch && method === 'POST') {
      const body = req.postDataJSON() as { name?: string }
      const dev = {
        id: 30 + state.devices.length,
        name: body.name || 'Gaming PC',
        online: false,
        chapterCount: 0,
        lastSeenAt: null,
        createdAt: '2026-12-27T01:00:00Z',
      }
      state.devices.push(dev)
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ device: dev }),
      })
    }

    const deviceUploadMatch = pathname.match(/^\/api\/manga\/(-\d+)\/upload$/)
    if (deviceUploadMatch && method === 'POST') {
      const id = Number(deviceUploadMatch[1])
      state.uploadedMangaIds.push(id)
      const item = state.manga.find((m) => m.id === id)
      const fp = String(item?.fingerprint ?? `fp-${Math.abs(id)}`)
      const upload = {
        uploadId: `upload-mock-${Math.abs(id)}`,
        filename: String(item?.fileName ?? 'Chapter.cbz'),
        profile: `device:${fp}`,
        size: 16_000_000,
        lastModified: 1700000000000,
        chunkSize: 8_000_000,
        totalChunks: 2,
        uploadedChunks: [0],
        uploadedCount: 1,
        status: 'active',
        complete: false,
        createdAt: '2026-12-27T01:00:00Z',
        updatedAt: '2026-12-27T01:00:01Z',
        folderId: null,
      }
      state.pendingUploads = [...state.pendingUploads.filter((u) => u.uploadId !== upload.uploadId), upload]
      return route.fulfill({
        status: 202,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, fingerprint: fp, filename: upload.filename }),
      })
    }

    if (pathname === '/api/admin/users/pending' && method === 'GET') {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(state.pendingUsers),
      })
    }

    const approveMatch = pathname.match(/^\/api\/admin\/users\/(\d+)\/approve$/)
    if (approveMatch && method === 'POST') {
      const id = Number(approveMatch[1])
      state.pendingUsers = state.pendingUsers.filter((u) => u.id !== id)
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true }) })
    }

    if (pathname === '/api/logs/stream') {
      return route.fulfill({
        status: 200,
        headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' },
        body: 'data: {"time":"01:12:04","level":"INFO","message":"Library scan completed (4 chapters)"}\n\n',
      })
    }

    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({}) })
  })
}

async function assertNoOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(2)
}

async function maybeShot(page: Page, name: string) {
  const dir = process.env.OHARA_SHOT_DIR
  if (!dir) return
  fs.mkdirSync(dir, { recursive: true })
  const vp = page.viewportSize()
  const prefix = vp && vp.width < 768 ? 'mobile' : 'desktop'
  await page.screenshot({ path: path.join(dir, `${prefix}-${name}.png`), fullPage: false })
}

test.describe('Ohara behavioral & visual contract', () => {
  test('Login screen works in standard and local LAN modes', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    state.authenticated = false
    await setupMocks(page, state)

    await page.goto('/login?local=1')
    const usernameInput = page.locator('input').first()
    await expect(usernameInput).toHaveValue('reader')
    await assertNoOverflow(page)

    await page.goto('/login')
    await maybeShot(page, 'login-dark')
    await page.locator('input').first().fill('emir')
    await page.locator('input[type="password"]').fill('secret')
    await page.locator('button[type="submit"]').click()
    await expect(page).toHaveURL(/\/$/)
    expect(errors).toEqual([])
  })

  test('Home shows Continue Reading, recent chapters, and allows removing an item', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    await setupMocks(page, state)

    await page.goto('/')
    await expect(page.getByText('Vagabond').first()).toBeVisible()
    await expect(page.getByText('Chainsaw Man').first()).toBeVisible()
    await assertNoOverflow(page)
    await maybeShot(page, 'home-dark')

    // Remove the first recent item
    const removeButtons = page.getByRole('button', { name: /remove/i })
    const initialCount = await removeButtons.count()
    expect(initialCount).toBeGreaterThan(0)
    await removeButtons.first().click()
    await expect.poll(() => state.hiddenIds.length).toBe(1)
    expect(errors).toEqual([])
  })

  test('Library browsing, search, source filter, and folder creation preserve behavior', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    await setupMocks(page, state)

    await page.goto('/library')
    await expect(page.getByText('Vagabond').first()).toBeVisible()
    await expect(page.getByText('Chainsaw Man').first()).toBeVisible()
    await assertNoOverflow(page)
    await maybeShot(page, 'library-dark')

    // Search filters down to Chainsaw Man
    const search = page.getByRole('searchbox')
    await search.fill('Chainsaw')
    await expect(page.getByText('Chainsaw Man').first()).toBeVisible()
    await expect(page.getByText('Blame!')).toHaveCount(0)
    await search.fill('')

    // Enter folder
    await page.getByText('Vagabond').first().click()
    await expect(page).toHaveURL(/\/library\?folder=/)
    await expect(page.getByText(/Ch\.? ?0*1/i).first()).toBeVisible()
    await assertNoOverflow(page)
    expect(errors).toEqual([])
  })

  test('Reader loads pages, navigates via keyboard, and syncs progress', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    await setupMocks(page, state)

    await page.goto('/reader?manga=1&page=0&total=24')
    await expect(page.locator('img[alt="Page 1"]:visible').first()).toBeVisible()
    await assertNoOverflow(page)
    await maybeShot(page, 'reader-dark')

    await page.keyboard.press('ArrowRight')
    await expect(page).toHaveURL(/page=1/)
    await expect.poll(() => state.progressUpdates.some((u) => u.id === 1 && u.page === 1)).toBe(true)
    expect(errors).toEqual([])
  })

  test('Continuous scroll stays top-to-bottom even when RTL preference is enabled', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    state.preferences['reader.scrollReadingForManga'] = 'true'
    state.preferences['reader.rightToLeftSwipeForManga'] = 'true'
    await setupMocks(page, state)

    await page.goto('/reader?manga=1&page=0&total=24')
    await expect(page.locator('[data-page="0"] img[alt="Page 1"]')).toBeVisible()

    // Pages must render in ascending 0..23 order from top to bottom
    const pageOrder = await page.locator('[data-page]').evaluateAll((els) =>
      els.map((el) => Number(el.getAttribute('data-page'))),
    )
    expect(pageOrder).toEqual(Array.from({ length: 24 }, (_, i) => i))

    // Page 1 must be visually above Page 2
    const page0Box = await page.locator('[data-page="0"]').boundingBox()
    const page1Box = await page.locator('[data-page="1"]').boundingBox()
    expect(page0Box).not.toBeNull()
    expect(page1Box).not.toBeNull()
    expect(page0Box!.y).toBeLessThan(page1Box!.y)

    // Overscrolling down at the bottom of Ch. 001 navigates to NEXT chapter (Ch. 002)
    const scrollContainer = page.locator('[data-page="0"]').locator('..')
    await scrollContainer.evaluate((el) => {
      el.scrollTop = el.scrollHeight
    })
    for (let i = 0; i < 6; i++) {
      await scrollContainer.dispatchEvent('wheel', { deltaY: 60, deltaMode: 0 })
    }
    await expect(page).toHaveURL(/manga=2/)

    // Overscrolling up at the top of Ch. 002 navigates to PREVIOUS chapter (Ch. 001)
    await expect(page.locator('[data-page="0"]')).toBeVisible()
    await scrollContainer.evaluate((el) => {
      el.scrollTop = 0
    })
    for (let i = 0; i < 6; i++) {
      await scrollContainer.dispatchEvent('wheel', { deltaY: -60, deltaMode: 0 })
    }
    await expect(page).toHaveURL(/manga=1/)
    expect(errors).toEqual([])
  })

  test('Settings toggles theme & preferences, manages devices, and Admin/Logs render cleanly', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    await setupMocks(page, state)

    await page.goto('/settings')
    await expect(page.getByText('Living Room PC')).toBeVisible()
    await assertNoOverflow(page)
    await maybeShot(page, 'settings-dark')

    // Device-code pairing approval flow via ?pair=
    await page.goto('/settings?pair=AB3K-9X2M')
    await expect(page.getByText('AB3K-9X2M')).toBeVisible()
    await page.getByRole('button', { name: /Approve device/i }).click()
    await expect(page.getByText(/Paired “Gaming PC”/i)).toBeVisible()
    await assertNoOverflow(page)

    // Switch to light theme
    const themeSwitch = page.getByRole('switch', { name: /theme|light|dark/i }).first()
    if (await themeSwitch.isVisible()) {
      await themeSwitch.click()
      await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
      await maybeShot(page, 'settings-light')
      await page.goto('/')
      await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
      await maybeShot(page, 'home-light')
    }

    // Admin approvals
    await page.goto('/admin/approvals')
    await expect(page.getByText('nami')).toBeVisible()
    await assertNoOverflow(page)
    await maybeShot(page, 'admin-light')

    // Logs
    await page.goto('/logs')
    await expect(page.getByText(/Library scan completed/i)).toBeVisible()
    await assertNoOverflow(page)
    expect(errors).toEqual([])
  })

  test('Locally streamed files expose Upload to server buttons across Library, Home, Reader, and Transfers', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    const state = createInitialState()
    state.folders.push({ id: -30, parentId: null, name: 'Monster', objectCount: 1 })
    state.manga.push({
      id: -201,
      folderId: -30,
      title: 'Monster Ch. 001',
      seriesTitle: 'Monster',
      fileName: 'Monster v01 c001.cbz',
      path: 'D:/Manga/Monster/c001.cbz',
      pageCount: 28,
      currentPage: 5,
      fileExtension: '.cbz',
      updatedAt: '2026-12-27T00:30:00Z',
      deviceId: 4,
      deviceName: 'Living Room PC',
      online: true,
      fingerprint: 'a'.repeat(64),
      sources: [{ type: 'device', deviceId: 4, deviceName: 'Living Room PC', online: true }],
      metadata: {
        volume: { start: { whole: 1, decimal: null }, end: null },
        chapter: { start: { whole: 1, decimal: null }, end: null },
        group: 'Viz',
        source: 'Digital',
        language: 'EN',
        revision: null,
        isOneshot: false,
        edition: '',
      },
      parserVersion: '1',
    })
    await setupMocks(page, state)

    // 1. Root Library shows Upload button on online virtual folder card
    await page.goto('/library')
    const folderUploadBtn = page.getByRole('button', { name: /Upload Monster to server/i })
    await expect(folderUploadBtn).toBeVisible()
    await assertNoOverflow(page)

    // 2. Inside virtual folder, header shows Upload to server CTA and card shows Upload button
    await page.getByRole('button', { name: /Open folder Monster/i }).click()
    await expect(page).toHaveURL(/\/library\?folder=-30/)
    await expect(page.getByRole('button', { name: /Upload to server/i })).toBeVisible()
    const cardUploadBtn = page.getByRole('button', { name: /Upload Monster/i })
    await expect(cardUploadBtn).toBeVisible()
    await cardUploadBtn.click()
    await expect.poll(() => state.uploadedMangaIds.includes(-201)).toBe(true)

    // Button transitions to live progress indicator (50%) and opens Transfers panel on click
    const progressBtn = page.getByRole('button', { name: /Uploading Monster.*50%/i })
    await expect(progressBtn).toBeVisible()
    await progressBtn.click()
    await expect(page.getByRole('dialog', { name: /Active transfers/i })).toBeVisible()
    await expect(page.getByText('Monster v01 c001.cbz')).toBeVisible()
    await page.getByRole('button', { name: /Cancel transfer/i }).click()
    await expect.poll(() => state.pendingUploads.length).toBe(0)
    await page.getByRole('dialog', { name: /Active transfers/i }).getByRole('button', { name: /Close transfers panel/i }).click()

    // 3. HomeView hero shows Upload to server button for the latest online streamed chapter
    await page.goto('/')
    await expect(page.getByRole('button', { name: /Upload Monster to server/i })).toBeVisible()
    await assertNoOverflow(page)

    // 4. ReaderView top HUD shows Upload button for online streamed chapter
    await page.goto('/reader?manga=-201&page=0&total=28')
    const readerUploadBtn = page.getByRole('button', { name: /Upload .* to server/i })
    if (!(await readerUploadBtn.isVisible())) {
      await page.keyboard.press('h')
    }
    await expect(readerUploadBtn).toBeVisible()
    await assertNoOverflow(page)

    expect(errors).toEqual([])
  })
})
