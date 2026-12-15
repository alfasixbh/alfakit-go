// The layout components, infolists and view page in Chrome:
//   node tests/browser/layout.mjs http://127.0.0.1:8302
// Posts: a view page with an infolist in sections. Drafts: a wizard to create (each step
// validated on the server), a callout and tabs to edit.
// Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ../alfakit/e2e).
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8302'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const page = await browser.newPage()
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
// A wizard step with errors answers 422 on purpose.
page.on('console', (message) => message.type() === 'error' && !message.text().includes('status of 422') && errors.push(message.text()))
const results = []
const check = async (name, run) => {
  try {
    await run()
    results.push(`PASS ${name}`)
  } catch (error) {
    results.push(`FAIL ${name}: ${error.message.split('\n')[0]}`)
  }
}
const visible = (locator) => locator.first().waitFor({ timeout: 5000 })
const title = `Wizard ${Date.now()}`

await check('sign in', async () => {
  await page.goto(`${base}/admin/login`)
  await page.getByLabel(/email/i).fill('admin@example.com')
  await page.getByLabel(/^password/i).fill('password')
  await page.getByRole('button', { name: /sign in/i }).click()
  await page.waitForURL(/\/admin$/)
})
await check('list: view row action', async () => {
  await page.goto(`${base}/admin/posts?sort=title&direction=asc`)
  await page.getByRole('link', { name: 'View' }).first().click()
  await page.waitForURL(/\/admin\/posts\/\d+$/)
})
await check('view page: heading, sections, entries', async () => {
  await visible(page.getByRole('heading', { name: 'Post 1', exact: true }))
  await visible(page.getByRole('heading', { name: 'Post', exact: true }))
  await visible(page.getByText('What readers see'))
  await visible(page.getByText('Body of post 1.'))
  await visible(page.getByText('Ada Admin'))
  await visible(page.getByText(/ago$/))
  await visible(page.getByText(/^(review|published|draft)$/))
})
await check('view page: collapsible section', async () => {
  await page.getByRole('button', { name: 'Toggle section' }).first().click()
  await page.getByText('Body of post 1.').waitFor({ state: 'hidden', timeout: 5000 })
})
await check('view page: edit header action', async () => {
  await page.getByRole('link', { name: 'Edit' }).first().click()
  await page.waitForURL(/\/admin\/posts\/\d+\/edit$/)
})
await check('edit page: view header action', async () => {
  const value = await page.getByRole('textbox', { name: 'Title' }).inputValue()
  if (value !== 'Post 1') throw new Error(value)
  await page.getByRole('link', { name: 'View' }).first().click()
  await page.waitForURL(/\/admin\/posts\/\d+$/)
})
await check('read-only panel: row opens the view page', async () => {
  await page.goto(`${base}/team/posts?sort=title&direction=asc`)
  await page.locator('tbody tr').first().click()
  await page.waitForURL(/\/team\/posts\/\d+$/)
  await visible(page.getByText('What readers see'))
  if (await page.getByRole('link', { name: 'Edit' }).count()) throw new Error('edit offered')
})
await check('wizard: step validated on the server', async () => {
  await page.goto(`${base}/admin/drafts/create`)
  await visible(page.getByText('Title and text'))
  // HasWizardForm: Create waits for the last step.
  if (await page.getByRole('button', { name: 'Create', exact: true }).count()) throw new Error('Create shows on the first step')
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await visible(page.getByText('The title field is required.'))
})
await check('wizard: next step and create', async () => {
  await page.getByRole('textbox', { name: 'Title' }).fill(title)
  await page.getByRole('button', { name: 'Next', exact: true }).click()
  await page.getByRole('combobox', { name: 'Status' }).waitFor({ timeout: 5000 })
  await page.getByRole('combobox', { name: 'Status' }).click()
  await page.getByRole('option', { name: 'Published' }).click()
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await page.waitForURL(/\/admin\/drafts\/\d+\/edit$/)
})
await check('edit form: callout and tabs', async () => {
  await visible(page.getByText('Drafts share the posts table'))
  const value = await page.getByRole('textbox', { name: 'Title' }).inputValue()
  if (value !== title) throw new Error(value)
  await page.getByRole('tab', { name: /Publishing/ }).click()
  await visible(page.getByRole('combobox', { name: 'Status' }))
  await visible(page.getByText('Visibility'))
})
await check('edit form: save from another tab', async () => {
  await page.getByRole('switch').click()
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await page.locator('[data-sonner-toast]').filter({ hasText: 'Saved' }).first().waitFor({ timeout: 5000 })
})
await browser.close()
console.log(results.join('\n'))
if (errors.length) console.log('BROWSER ERRORS\n' + [...new Set(errors)].join('\n'))
process.exit(results.some((line) => line.startsWith('FAIL')) || errors.length ? 1 : 0)
