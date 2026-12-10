// Walks the panel the generators wrote into a fresh Laravel Go app (scripts/fresh-app.sh):
// sign-in, the dashboard's widget, the generated resources' list, create, view and edit pages,
// the relation manager, the custom page and a missing record's 404.
//   node scripts/generated-app.mjs http://127.0.0.1:8310
// Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ~/Herd/alfakit/e2e).
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8310'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const page = await browser.newPage()
const errors = []
page.on('response', (response) => response.status() === 404 && !response.url().includes('/999999') && console.log('404', response.url()))
page.on('pageerror', (error) => errors.push(error.message))
// The missing record's page logs its 404.
let missing = false
page.on('console', (message) => message.type() === 'error' && !/status of 422/.test(message.text()) && !(missing && /status of 404/.test(message.text())) && errors.push(message.text()))
const results = []
const check = async (name, run) => {
  try {
    await run()
    results.push(`PASS ${name}`)
  } catch (error) {
    results.push(`FAIL ${name}: ${error.message.split('\n')[0]}`)
  }
}
const field = (name) => page.locator(`#alfakit-${name}`)
const expectValue = async (name, expected) => {
  const value = await field(name).inputValue()
  if (value !== expected) throw new Error(`${name} is ${JSON.stringify(value)}, not ${JSON.stringify(expected)}`)
}
const toast = (text) => page.locator('[data-sonner-toast]').filter({ hasText: text }).first().waitFor({ timeout: 5000 })
const heading = (text) => page.getByRole('heading', { name: text, exact: true }).first().waitFor({ timeout: 5000 })
const title = `Generated ${Date.now()}`
const category = `Category ${Date.now()}`

await check('sign in, the dashboard shows the generated widget', async () => {
  await page.goto(`${base}/admin/login`)
  await page.getByLabel(/email/i).fill('admin@example.com')
  await page.getByLabel(/^password/i).fill('password')
  await page.getByRole('button', { name: /sign in/i }).click()
  await page.waitForURL(/\/admin$/)
  await page.getByText('Stats Overview').first().waitFor({ timeout: 5000 })
  await page.getByText('Users', { exact: true }).first().waitFor({ timeout: 5000 })
})
await check('categories: create', async () => {
  await page.goto(`${base}/admin/categories/create`)
  await page.getByRole('textbox', { name: 'Name' }).fill(category)
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await toast('Created')
})
await check('posts: the list', async () => {
  await page.goto(`${base}/admin/posts`)
  await heading('Posts')
})
await check('posts: create errors', async () => {
  await page.goto(`${base}/admin/posts/create`)
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await page.getByText('The title field is required.').waitFor({ timeout: 5000 })
})
await check('posts: create with a category', async () => {
  await page.getByRole('textbox', { name: 'Title' }).fill(title)
  await page.getByRole('combobox', { name: 'Category' }).click()
  await page.getByRole('option', { name: category }).click()
  await page.getByRole('spinbutton', { name: 'Views' }).fill('42')
  // One value of each column type: decimal, date, date-time, time, boolean, colour, JSON.
  await field('price').fill('12.5')
  await field('published_on').fill('2026-03-04')
  await field('published_at').fill('2026-02-03T10:30')
  await field('reminder').fill('09:15')
  await page.getByRole('switch', { name: 'Is featured' }).click()
  await field('accent_color').fill('#ff0000')
  await field('accent_color').blur()
  if (await page.getByRole('button', { name: 'Add row' }).count()) {
    // A key-value field: the json column on MySQL, MariaDB and PostgreSQL.
    await page.getByRole('button', { name: 'Add row' }).click()
    await page.getByRole('textbox', { name: /^key/i }).last().fill('lang')
    await page.getByRole('textbox', { name: /^value/i }).last().fill('en')
  } else {
    await field('metadata').fill('{"lang":"en"}')
  }
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await page.waitForURL(/\/admin\/posts\/\d+$/)
  await toast('Created')
})
await check('posts: the view page', async () => {
  await page.getByText(title).first().waitFor({ timeout: 5000 })
  await page.getByText(category).first().waitFor({ timeout: 5000 })
})
await check('posts: edit shows each saved value again', async () => {
  await page.goto(`${page.url()}/edit`)
  await expectValue('views', '42')
  const price = await field('price').inputValue()
  if (!['12.5', '12.50'].includes(price)) throw new Error(`price is ${price}`)
  await expectValue('published_on', '2026-03-04')
  await expectValue('published_at', '2026-02-03T10:30')
  await expectValue('reminder', '09:15')
  await expectValue('accent_color', '#ff0000')
  if ((await page.getByRole('switch', { name: 'Is featured' }).getAttribute('aria-checked')) !== 'true') throw new Error('is_featured')
  if ((await page.locator('input[value="lang"]').count()) === 0 && !(await field('metadata').inputValue()).includes('lang')) throw new Error('metadata')
})
await check('posts: edit, with the comments relation manager', async () => {
  await page.getByRole('textbox', { name: 'Title' }).fill(`${title} edited`)
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.getByText('Comments').first().waitFor({ timeout: 5000 })
})
await check('comments: create in the manager', async () => {
  await page.getByRole('button', { name: /new comment/i }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox', { name: 'Author name' }).fill('Grace')
  await dialog.locator('[contenteditable="true"]').first().fill('A generated comment')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await toast('Created')
  await page.getByRole('cell', { name: 'Grace' }).waitFor({ timeout: 5000 })
})
await check('posts: the list shows the post', async () => {
  await page.goto(`${base}/admin/posts?search=${encodeURIComponent(title)}`)
  await page.getByRole('cell', { name: `${title} edited` }).waitFor({ timeout: 5000 })
})
await check('posts: search ignores case, filters by category and featured', async () => {
  await page.goto(`${base}/admin/posts?search=${encodeURIComponent(title.toUpperCase())}`)
  await page.getByRole('cell', { name: `${title} edited` }).waitFor({ timeout: 5000 })
  await page.goto(`${base}/admin/posts?filters[is_featured][value]=1`)
  await page.getByRole('cell', { name: `${title} edited` }).waitFor({ timeout: 5000 })
  await page.goto(`${base}/admin/posts?filters[is_featured][value]=0`)
  await page.getByText(/no posts/i).first().waitFor({ timeout: 5000 })
})
await check('the custom page', async () => {
  await page.goto(`${base}/admin/reports`)
  await heading('Reports')
  await page.getByText('Describe the page here.').waitFor({ timeout: 5000 })
})
await check('a missing record answers 404', async () => {
  missing = true
  const response = await page.goto(`${base}/admin/posts/999999`)
  if (response.status() !== 404) throw new Error(String(response.status()))
  // The panel's Error page renders it (a blank page when the entry does not register it).
  await page.getByText('404', { exact: true }).first().waitFor({ timeout: 5000 })
})
await check('no page errors', async () => {
  if (errors.length) throw new Error(errors.join(' | '))
})

await browser.close()
console.log(results.join('\n'))
process.exit(results.some((line) => line.startsWith('FAIL')) ? 1 : 0)
