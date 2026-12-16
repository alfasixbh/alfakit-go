// The public demo in Chrome (ALFAKIT_DEMO=true, after `./app demo:reset`): the sign-in page
// shows the demo account, signing in with it works, the main pages render without errors,
// the sidebar shows the next reset, and the safeguards hold.
//   node tests/browser/demo/walkthrough.mjs http://127.0.0.1:8213
// It lives outside tests/browser/*.mjs because scripts/browser.sh runs those on the usual
// seed. Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ../alfakit/e2e).
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8213'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const page = await browser.newPage()
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
page.on('console', (message) => message.type() === 'error' && errors.push(message.text()))
const results = []
const check = async (name, run) => {
  try {
    await run()
    results.push(`PASS ${name}`)
  } catch (error) {
    results.push(`FAIL ${name}: ${error.message.split('\n')[0]}`)
  }
}

await check('the sign-in page shows the demo account and no registration', async () => {
  await page.goto(`${base}/`)
  await page.waitForURL(/\/admin\/login$/)
  await page.locator('[data-slot="demo-login"]').getByText('demo@alfakit.dev').waitFor()
  if (await page.getByRole('link', { name: /sign up|register/i }).count()) throw new Error('registration link')
  if (await page.getByText(/forgot/i).count()) throw new Error('password reset link')
})
await check('sign in with the demo account', async () => {
  await page.getByLabel(/email/i).fill('demo@alfakit.dev')
  await page.getByLabel(/^password/i).fill('password')
  await page.getByRole('button', { name: /sign in/i }).click()
  await page.waitForURL(/\/admin$/)
})
await check('the dashboard draws its widgets and the reset note', async () => {
  await page.locator('[data-slot="demo-reset"]').getByText(/resets every hour/).waitFor()
  await page.getByText('Posts per status').waitFor()
  await page.getByText('Latest posts').waitFor()
})
for (const [path, text] of [
  ['/admin/posts', 'Showing 1'],
  ['/admin/posts/1', 'Featured'],
  ['/admin/posts/1/edit', 'Title'],
  ['/admin/articles', 'Showing 1'],
  ['/admin/showcase-items/1/edit', 'Rich text'],
  ['/admin/drafts', 'Drafts'],
  ['/admin/reports', 'Reports'],
  ['/team', 'Team'],
  ['/reports', 'Reports'],
]) {
  await check(`${path} renders`, async () => {
    const response = await page.goto(`${base}${path}`)
    if (response.status() !== 200) throw new Error(`status ${response.status()}`)
    await page.getByText(text).first().waitFor()
  })
}
await check('the posts list pages through many rows', async () => {
  await page.goto(`${base}/admin/posts`)
  await page.getByText(/of 1[4-9][0-9]/).first().waitFor()
})
await check('create a post', async () => {
  await page.goto(`${base}/admin/posts/create`)
  await page.getByRole('textbox', { name: 'Title' }).fill('Hello from the demo')
  await page.getByRole('combobox', { name: 'Status' }).click()
  await page.getByRole('option', { name: 'Draft' }).click()
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  // Posts have a view page: a new post opens there.
  await page.waitForURL(/\/admin\/posts\/\d+$/)
})
await check('Arabic, right to left', async () => {
  await page.goto(`${base}/admin`)
  await page.evaluate(async () => {
    const xsrf = decodeURIComponent((document.cookie.split('; ').find((row) => row.startsWith('XSRF-TOKEN=')) ?? '').split('=')[1] ?? '')
    await fetch('/admin/_alfakit/locale', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-XSRF-TOKEN': xsrf, Accept: 'application/json' }, body: JSON.stringify({ locale: 'ar' }) })
  })
  await page.reload()
  await page.locator('html[dir="rtl"]').waitFor()
  await page.locator('[data-slot="demo-reset"]').getByText(/كل ساعة/).waitFor()
})
await check('no profile page', async () => {
  const response = await page.goto(`${base}/admin/profile`)
  if (response.status() !== 404) throw new Error(`status ${response.status()}`)
})

await browser.close()
const pageErrors = errors.filter((text) => !text.includes('404'))
for (const line of results) console.log(line)
if (pageErrors.length) console.log(`FAIL browser errors:\n  ${pageErrors.join('\n  ')}`)
process.exit(results.some((line) => line.startsWith('FAIL')) || pageErrors.length ? 1 : 0)
