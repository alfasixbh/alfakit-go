// The Articles table in Chrome: the relationship column (display, sort, search), filters (URL
// and form), grouping, summaries, the "all" page option, the editable toggle, select and text
// input cells, reordering, the column manager, and bulk delete/restore with the trashed filter.
//   node tests/browser/tables.mjs http://127.0.0.1:8303
// Run on a freshly seeded database (`./app migrate:fresh --seed`): it changes the articles.
// Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ../alfakit/e2e).
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8303'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const page = await browser.newPage()
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
// The invalid rating check expects a 422: that one is not an error.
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
const expect = (condition, message) => {
  if (!condition) throw new Error(message)
}
// Cell texts of a column, by its header.
const column = async (header) => {
  const headers = await page.locator('thead th').evaluateAll((ths) => ths.map((th) => th.innerText.trim().toLowerCase()))
  const index = headers.indexOf(header.toLowerCase())
  if (index < 0) throw new Error(`no column ${header} in ${headers.join(',')}`)
  return page.locator('tbody tr').evaluateAll(
    (trs, i) => trs.filter((tr) => tr.cells.length > i).map((tr) => tr.cells[i].innerText.trim()),
    index,
  )
}
const visit = async (query) => {
  await page.goto(`${base}/admin/articles${query}`)
  await page.locator('tbody tr').first().waitFor()
}
const row = (title) => page.locator('tbody tr').filter({ has: page.getByText(title, { exact: true }) }).first()
const cellResponse = () => page.waitForResponse((response) => response.url().includes('/_alfakit/table/cell'))
const toast = (text) => page.locator('[data-sonner-toast]').filter({ hasText: text }).first().waitFor({ timeout: 5000 })
// The bulk actions bar's button, the first with exactly this text (Svelte keeps the spaces
// around it).
const bulkButton = (name) => page.locator('button').filter({ hasText: new RegExp(`^\\s*${name}\\s*$`) }).first()
const sorted = (list) => [...list].sort().join(',')

await check('sign in', async () => {
  await page.goto(`${base}/admin/login`)
  await page.getByLabel(/email/i).fill('admin@example.com')
  await page.getByLabel(/^password/i).fill('password')
  await page.getByRole('button', { name: /sign in/i }).click()
  // Signing in lands on the dashboard.
  await page.waitForURL(/\/admin$/)
})

await check('relationship column shows the author, placeholder without one', async () => {
  await visit('?perPage=25&sort=title&direction=asc')
  const titles = await column('Title')
  const authors = await column('Author')
  const byTitle = Object.fromEntries(titles.map((title, index) => [title, authors[index]]))
  expect(byTitle['Article 1'] === 'Ada Admin', `Article 1: ${byTitle['Article 1']}`)
  expect(byTitle['Article 2'] === 'Bob Writer', `Article 2: ${byTitle['Article 2']}`)
  expect(byTitle['Article 5'] === 'No author', `Article 5: ${byTitle['Article 5']}`)
})

await check('sort by the relationship column', async () => {
  await visit('?perPage=25&sort=author.name&direction=desc')
  const authors = (await column('Author')).filter((author) => author !== 'No author')
  expect(authors[0] === 'Bob Writer' && authors.at(-1) === 'Ada Admin', authors.join(','))
})

await check('search through the relationship column', async () => {
  await visit('?perPage=25&search=Bob')
  const authors = await column('Author')
  expect(authors.length === 5 && authors.every((author) => author === 'Bob Writer'), authors.join(','))
})

await check('select filter (multiple) from the URL, with its indicator', async () => {
  await visit('?perPage=25&filters[status][values][0]=draft')
  const titles = await column('Title')
  expect(sorted(titles) === 'Article 12,Article 3,Article 6,Article 9', titles.join(','))
  await page.getByText('Status: Draft').first().waitFor({ timeout: 5000 })
})

await check('relationship filter: articles without an author', async () => {
  await visit('?perPage=25&filters[author][value]=__empty&sort=title&direction=asc')
  const titles = await column('Title')
  expect(titles.join(',') === 'Article 10,Article 5', titles.join(','))
})

await check('ternary filter from the filters form', async () => {
  await visit('?perPage=25')
  await page.getByRole('button', { name: 'Filters' }).click()
  await page.getByRole('combobox', { name: 'Featured' }).click()
  await page.getByRole('option', { name: 'Yes' }).click()
  await page.waitForURL(/filters%5Bis_featured%5D%5Bvalue%5D=1|filters\[is_featured\]\[value\]=1/)
  await page.keyboard.press('Escape')
  await page.waitForTimeout(300)
  const titles = await column('Title')
  expect(sorted(titles) === 'Article 12,Article 4,Article 8', titles.join(','))
})

await check('searchable relationship filter searches on the server', async () => {
  await visit('?perPage=25&sort=title&direction=asc')
  await page.getByRole('button', { name: 'Filters' }).click()
  await page.getByRole('combobox', { name: 'Author' }).click()
  // Type once the select's search input has focus (Svelte moves it there after opening).
  await page.waitForFunction(() => document.activeElement?.tagName === 'INPUT', null, { timeout: 5000 })
  const searched = page.waitForResponse((response) => response.url().includes('/_alfakit/schema/options') && response.url().includes('search=bob'))
  await page.keyboard.type('bob')
  const response = await searched
  if (response.status() !== 200) throw new Error(`options: ${response.status()}`)
  await page.getByRole('option', { name: 'Bob Writer', exact: true }).click({ timeout: 5000 })
  await page.waitForURL(/filters%5Bauthor%5D%5Bvalue%5D=|filters\[author\]\[value\]=/)
  await page.keyboard.press('Escape')
  await page.waitForTimeout(300)
  const authors = await column('Author')
  expect(authors.length === 5 && authors.every((author) => author === 'Bob Writer'), authors.join(','))
})

await check('group by status', async () => {
  await visit('?perPage=25')
  await page.locator('label', { hasText: 'Group by' }).locator('select').selectOption('status')
  await page.waitForURL(/group=status/)
  await page.getByText('Status: draft').first().waitFor({ timeout: 5000 })
  const lines = (await page.locator('tbody').innerText()).split('\n').map((line) => line.trim()).filter(Boolean)
  const groups = lines.filter((line) => line.startsWith('Status: '))
  expect(groups.join(',') === 'Status: draft,Status: published,Status: review', groups.join(','))
})

await check('summaries: this page and all articles', async () => {
  await visit('?perPage=5&sort=title&direction=asc')
  const footer = await page.locator('tfoot').innerText()
  // Articles 1, 10, 11, 12, 2 rate 2, 1, 2, none, 3; all twelve rate 30 (average 3).
  expect(/This page[\s\S]*Sum\s+8[\s\S]*Average\s+2/.test(footer), footer)
  expect(/All articles[\s\S]*Sum\s+30[\s\S]*Average\s+3/.test(footer), footer)
})

await check('page option "all" lists every article', async () => {
  await visit('?perPage=all')
  expect((await column('Title')).length === 12, 'not 12 rows')
})

await check('editable toggle column saves through the cell endpoint', async () => {
  await visit('?search=Article%203')
  const before = await row('Article 3').getByRole('switch').getAttribute('aria-checked')
  const response = cellResponse()
  await row('Article 3').getByRole('switch').click()
  expect((await response).status() === 200, 'cell endpoint did not answer 200')
  await visit('?search=Article%203')
  const after = await row('Article 3').getByRole('switch').getAttribute('aria-checked')
  expect(before !== after, `still ${after}`)
})

await check('editable select column saves an option', async () => {
  await visit('?search=Article%201&sort=title&direction=asc')
  const response = cellResponse()
  await row('Article 1').getByRole('combobox', { name: 'Status' }).selectOption('published')
  expect((await response).status() === 200, 'cell endpoint did not answer 200')
  await visit('?search=Article%201&sort=title&direction=asc')
  const value = await row('Article 1').getByRole('combobox', { name: 'Status' }).inputValue()
  expect(value === 'published', value)
})

await check('editable text input column: rules refuse, a valid value saves', async () => {
  await visit('?search=Article%201&sort=title&direction=asc')
  const input = row('Article 1').getByRole('spinbutton', { name: 'Rating' })
  let response = cellResponse()
  await input.fill('99')
  await input.press('Enter')
  expect((await response).status() === 422, 'a rating of 99 was not refused')
  await page.getByText('The rating field must not be greater than 10.').first().waitFor({ timeout: 5000 })
  response = cellResponse()
  await input.fill('7')
  await input.press('Enter')
  expect((await response).status() === 200, 'a rating of 7 was not saved')
  await visit('?search=Article%201&sort=title&direction=asc')
  const value = await row('Article 1').getByRole('spinbutton', { name: 'Rating' }).inputValue()
  expect(value === '7', value)
})

await check('reorder: move the first article down, then save with Done', async () => {
  await visit('')
  await page.getByRole('button', { name: 'Reorder' }).click()
  await page.waitForURL(/reordering=1/)
  await page.getByRole('button', { name: 'Move down' }).first().waitFor()
  const before = (await column('Title')).slice(0, 2)
  await page.getByRole('button', { name: 'Move down' }).first().click()
  const response = page.waitForResponse((response) => response.url().includes('/_alfakit/table/reorder'))
  await page.getByRole('button', { name: 'Done' }).click()
  expect((await response).ok(), 'reorder endpoint failed')
  await visit('?reordering=1')
  const after = (await column('Title')).slice(0, 2)
  expect(after[0] === before[1] && after[1] === before[0], `${before.join(',')} -> ${after.join(',')}`)
})

await check('column manager: hide a toggleable column, move a column', async () => {
  await visit('?perPage=25')
  await page.getByRole('button', { name: 'Columns' }).click()
  await page.getByRole('checkbox', { name: 'Published' }).click()
  await page.waitForURL(/columns/)
  const response = page.waitForResponse((response) => response.url().includes('/_alfakit/table/columns'))
  await page.getByRole('button', { name: 'Move Author up' }).click()
  expect((await response).ok(), 'columns endpoint failed')
  await page.keyboard.press('Escape')
  await page.waitForTimeout(300)
  let headers = await page.locator('thead th').evaluateAll((ths) => ths.map((th) => th.innerText.trim().toLowerCase()).filter(Boolean))
  expect(!headers.includes('published'), headers.join(','))
  // The order is kept in the session: a fresh visit shows Author first.
  await visit('')
  headers = await page.locator('thead th').evaluateAll((ths) => ths.map((th) => th.innerText.trim().toLowerCase()).filter(Boolean))
  expect(headers[0] === 'author' && headers[1] === 'title', headers.join(','))
  await page.getByRole('button', { name: 'Columns' }).click()
  await page.getByRole('button', { name: 'Reset' }).click()
  await page.keyboard.press('Escape')
})

await check('bulk delete, the trashed filter lists them, bulk restore', async () => {
  await visit('?perPage=25&sort=title&direction=asc&search=Article%201')
  // Article 1, 10, 11, 12: select the first two.
  const rows = page.locator('tbody tr')
  await rows.nth(0).getByRole('checkbox').click()
  await rows.nth(1).getByRole('checkbox').click()
  const selected = (await column('Title')).slice(0, 2)
  let request = page.waitForRequest((request) => request.url().includes('/_alfakit/actions') && request.method() === 'POST')
  await bulkButton('Delete').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click()
  const body = (await request).postDataJSON()
  expect(Array.isArray(body.records) && body.records.length === 2, JSON.stringify(body))
  await toast('Deleted')
  await page.waitForTimeout(300)
  const left = await column('Title')
  expect(!left.some((title) => selected.includes(title)), `still listed: ${left.join(',')}`)

  await visit('?perPage=25&sort=title&direction=asc&filters[trashed][value]=0')
  const trashed = await column('Title')
  expect(sorted(trashed) === sorted(selected), `only trashed: ${trashed.join(',')}`)
  await page.locator('thead').getByRole('checkbox').click()
  request = page.waitForRequest((request) => request.url().includes('/_alfakit/actions') && request.method() === 'POST')
  await bulkButton('Restore').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Restore', exact: true }).click()
  await request
  await toast('Restored')
  await visit('?perPage=25&sort=title&direction=asc&search=Article%201')
  const back = await column('Title')
  expect(selected.every((title) => back.includes(title)), `not restored: ${back.join(',')}`)
})

await check('bulk delete of every article matching the filters (allRecords)', async () => {
  const query = '?perPage=5&filters[status][values][0]=draft&filters[status][values][1]=review'
  await visit(query)
  await page.locator('thead').getByRole('checkbox').click()
  await page.getByText(/^Select all/).first().click()
  const request = page.waitForRequest((request) => request.url().includes('/_alfakit/actions') && request.method() === 'POST')
  await bulkButton('Delete').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click()
  const body = (await request).postDataJSON()
  await toast('Deleted')
  expect(body.allRecords, JSON.stringify(body))
  await page.goto(`${base}/admin/articles${query}`)
  await page.waitForLoadState('networkidle')
  expect((await page.locator('tbody tr').filter({ hasText: 'Article' }).count()) === 0, 'draft and review articles still listed')
})

await browser.close()
console.log(results.join('\n'))
if (errors.length) console.log(`errors:\n${[...new Set(errors)].join('\n')}`)
process.exit(results.some((line) => line.startsWith('FAIL')) || errors.length ? 1 : 0)
