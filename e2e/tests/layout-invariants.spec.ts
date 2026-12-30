import { expect, test, type Locator } from '@playwright/test'
import { token } from '../playwright.config'
import { chooseAppMenu, openNewSession, showPane } from './pane'

function contrast(locator: Locator) {
  return locator.evaluate((el) => {
    const rgb = (value: string) => (value.match(/[\d.]+/g) ?? []).map(Number)
    const luminance = (values: number[]) => {
      const [r, g, b] = values.map((v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
    }
    let surface: Element | null = el
    while (surface && rgb(getComputedStyle(surface).backgroundColor)[3] === 0) surface = surface.parentElement
    if (!surface) throw new Error('No painted surface')
    const a = luminance(rgb(getComputedStyle(el).color).slice(0, 3))
    const b = luminance(rgb(getComputedStyle(surface).backgroundColor).slice(0, 3))
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
  })
}

test('EmptyChat recent sessions stay within the viewport and hide standalone chat UUID folders', async ({ page }) => {
  const headers = { Authorization: `Bearer ${token}` }
  await page.request.post('/api/sessions', { headers, data: { agent: 'claude', cwd: '/tmp' } })
  const chatRes = await page.request.post('/api/chats', { headers, data: { agent: 'claude' } })
  expect(chatRes.ok()).toBe(true)
  const chat = (await chatRes.json()) as { id: string; chatWorkspace: string }

  await page.goto(`/?token=${token}`)
  await showPane(page, 'Chat')
  const hero = page.locator('main.chat.empty .hero')
  await expect(hero).toBeVisible()
  const row = page.locator('.empty-session').first()
  await expect(row).toBeVisible()

  const vw = page.viewportSize()!.width
  const [heroBox, rowBox] = await Promise.all([hero.boundingBox(), row.boundingBox()])
  expect(heroBox!.x).toBeGreaterThanOrEqual(0)
  expect(heroBox!.x + heroBox!.width).toBeLessThanOrEqual(vw + 1)
  expect(rowBox!.x + rowBox!.width).toBeLessThanOrEqual(vw + 1)
  expect(await hero.textContent()).not.toContain(chat.chatWorkspace)
})

test('lazy screen loading indicators are visible and inset from window edges', async ({ page }) => {
  let releaseTerm!: () => void
  const termGate = new Promise<void>((r) => { releaseTerm = r })
  await page.route('**/assets/TerminalWorkspace-*.js', async (route) => {
    await termGate
    await route.continue().catch(() => {})
  })
  await page.goto(`/terminal?token=${token}`)
  const termLoading = page.getByRole('status').filter({ hasText: 'loading terminals…' })
  try {
    await expect(termLoading).toBeVisible()
    const box = (await termLoading.boundingBox())!
    expect(box.width).toBeGreaterThan(20)
    expect(box.height).toBeGreaterThan(10)
    expect(box.x).toBeGreaterThanOrEqual(12)
  } finally {
    releaseTerm()
  }
  await expect(page.getByRole('button', { name: 'New terminal', exact: true })).toBeVisible()
})

test('NewSessionDialog fits all 5 agents without overflow and gives multiline height to First message', async ({ page }) => {
  await page.goto(`/?token=${token}`)
  await openNewSession(page)
  const dialog = page.getByRole('dialog', { name: 'New session', exact: true })
  const buttons = dialog.locator('.session-agent-picker button')
  await expect(buttons).toHaveCount(5)
  const overflows = await buttons.evaluateAll((els) =>
    els.map((el) => ({ text: el.textContent?.trim(), over: el.scrollWidth - el.clientWidth })),
  )
  for (const item of overflows) {
    expect(item.over, `agent button ${item.text} overflowed`).toBeLessThanOrEqual(1)
  }

  const textarea = dialog.getByLabel('First message')
  const taBox = (await textarea.boundingBox())!
  expect(taBox.height).toBeGreaterThanOrEqual(64)
})

test('settings-based dialogs keep inner padding around their content', async ({ page }) => {
  await page.goto(`/?token=${token}`)
  await chooseAppMenu(page, 'Scheduled tasks')
  const dialog = page.getByRole('dialog', { name: 'Scheduled tasks', exact: true })
  await expect(dialog).toBeVisible()
  const inset = await dialog.evaluate((el) => {
    const d = el.getBoundingClientRect()
    const child = el.querySelector('.settings-body')?.firstElementChild?.getBoundingClientRect()
    return child ? { left: child.left - d.left, right: d.right - child.right } : { left: 0, right: 0 }
  })
  expect(inset.left).toBeGreaterThanOrEqual(12)
  expect(inset.right).toBeGreaterThanOrEqual(12)
})

test('framed color schemes keep readable contrast on Diagnostics, Server, and Issues & PRs', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('gc.appearance', JSON.stringify({ theme: 'light', scheme: 'denim' }))
  })
  await page.goto(`/diagnostics?token=${token}`)
  const diagNote = page.locator('.diagnostics-header p')
  await expect(diagNote).toBeVisible()
  expect(await contrast(diagNote)).toBeGreaterThanOrEqual(4.5)

  await page.goto(`/server?token=${token}`)
  const serverMeta = page.locator('.server-meta').first()
  await expect(serverMeta).toBeVisible()
  expect(await contrast(serverMeta)).toBeGreaterThanOrEqual(4.5)

  await chooseAppMenu(page, 'Issues & PRs')
  const boardHeading = page.locator('.git-board h2')
  await expect(boardHeading).toBeVisible()
  expect(await contrast(boardHeading)).toBeGreaterThanOrEqual(4.5)
})
