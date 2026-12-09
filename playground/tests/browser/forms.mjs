// Every form field of the playground's Showcase resource, rendered by @alfakit/react:
//   node tests/browser/forms.mjs http://127.0.0.1:8301
// Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ../alfakit/e2e).
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8301'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const page = await browser.newPage({ viewport: { width: 1280, height: 1600 } })
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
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
const toast = (text) => page.locator('[data-sonner-toast]').filter({ hasText: text }).first().waitFor({ timeout: 5000 })
const field = (name) => page.locator(`#alfakit-${name}`)
const expectValue = async (name, expected) => {
  const value = await field(name).inputValue()
  if (value !== expected) throw new Error(`${name}: ${JSON.stringify(value)} != ${JSON.stringify(expected)}`)
}
const label = (text) => page.locator('label').filter({ hasText: new RegExp(`^\\s*${text}\\s*\\*?\\s*$`) })
const title = `Showcase ${Date.now()}`
const slug = title.toLowerCase().replace(/ /g, '-')

await check('sign in', async () => {
  await page.goto(`${base}/admin/login`)
  await page.getByLabel(/email/i).fill('admin@example.com')
  await page.getByLabel(/^password/i).fill('password')
  await page.getByRole('button', { name: /sign in/i }).click()
  // Signing in lands on the dashboard.
  await page.waitForURL(/\/admin$/)
})

await check('every field renders', async () => {
  await page.goto(`${base}/admin/showcase-items/create`)
  for (const label of ['Title', 'Slug', 'Email', 'Quantity', 'Summary', 'Category', 'Status', 'Tags', 'Kind', 'Priority', 'Is active', 'Terms accepted',
    'Published on', 'Starts at', 'Color', 'Code', 'Amount', 'Amount (cents)', 'Rating', 'Icon', 'Keywords', 'Meta', 'Snippet', 'Title translations']) {
    await page.locator('label').filter({ hasText: new RegExp(`^\\s*${label.replace(/[()]/g, '\\$&')}\\s*\\*?\\s*$`) }).first().waitFor({ timeout: 5000 })
  }
})

await check('live title fills the slug (afterStateUpdated)', async () => {
  await field('title').fill(title)
  await field('title').blur()
  await page.waitForFunction((expected) => document.querySelector('#alfakit-slug')?.value === expected, slug, { timeout: 5000 })
})

await check('live select shows a conditional field', async () => {
  if (await label('Published at').count()) throw new Error('shown before')
  await page.getByRole('combobox', { name: 'Status' }).click()
  await page.getByRole('option', { name: 'Published' }).click()
  await label('Published at').waitFor({ timeout: 5000 })
})

await check('relationship select', async () => {
  await page.getByRole('combobox', { name: 'Category' }).click()
  await page.getByRole('option', { name: 'Guides' }).click()
})

await check('server-side validation', async () => {
  await field('email').fill('not-an-email')
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await page.getByText('The email field must be a valid email address.').waitFor({ timeout: 5000 })
  await page.getByText('The published at field is required.').waitFor({ timeout: 5000 })
})

await check('fill the rest and create', async () => {
  await field('email').fill('ada@example.com')
  await field('published_at').fill('2026-02-03T10:30')
  await field('quantity').fill('12.5')
  await field('summary').fill('A short summary.')
  await page.getByRole('checkbox', { name: 'Rust' }).check()
  await page.getByRole('radio', { name: 'Video' }).check()
  await page.getByRole('button', { name: 'High' }).click()
  await page.getByRole('switch', { name: 'Is active' }).click()
  await page.getByRole('checkbox', { name: 'Terms accepted' }).check()
  await field('published_on').fill('2026-03-04')
  await field('starts_at').fill('09:15')
  await field('color').fill('#ff0000')
  await field('color').blur()
  await field('code').fill('1234')
  await field('amount').fill('19.9')
  await field('amount_cents').fill('7.25')
  await field('keywords').fill('gamma')
  await field('keywords').press('Enter')
  await page.getByRole('button', { name: 'Add row' }).click()
  const row = page.locator('[data-slot="key-value"] input, table input').filter({ hasNot: page.locator('[type=hidden]') })
  const inputs = await page.locator('input').evaluateAll((all) => all.filter((input) => input.closest('fieldset, div')?.textContent?.includes('Add row')).length)
  void inputs
  await page.getByRole('textbox', { name: /^key/i }).last().fill('lang')
  await page.getByRole('textbox', { name: /^value/i }).last().fill('en')
  void row
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await page.waitForURL(/\/edit$/, { timeout: 10000 })
  await toast('Created')
})

await check('values are saved and shown again', async () => {
  await page.reload()
  await expectValue('title', title)
  await expectValue('slug', slug)
  await expectValue('email', 'ada@example.com')
  await expectValue('amount', '19.90')
  await expectValue('amount_cents', '7.25')
  await expectValue('quantity', '12.5')
  await expectValue('published_at', '2026-02-03T10:30')
  await expectValue('starts_at', '09:15')
  await expectValue('color', '#ff0000')
  await expectValue('code', '1234')
  if (!(await page.getByRole('checkbox', { name: 'Rust' }).isChecked())) throw new Error('tags')
  if (!(await page.getByRole('radio', { name: 'Video' }).isChecked())) throw new Error('radio')
  if ((await page.getByRole('switch', { name: 'Is active' }).getAttribute('aria-checked')) !== 'true') throw new Error('toggle')
  await expectValue('published_on', '2026-03-04')
  await page.getByText('gamma', { exact: true }).waitFor({ timeout: 3000 })
  // The input's value, not its attribute: Svelte and Vue set the property only.
  if (!(await page.locator('input').evaluateAll((inputs) => inputs.some((input) => input.value === 'lang')))) throw new Error('key-value row')
})

await check('repeater and builder', async () => {
  await page.getByRole('button', { name: 'Add to items' }).click()
  await field('items-0-name').fill('Pen')
  await field('items-0-qty').fill('3')
  await page.getByRole('button', { name: 'Add to items' }).click()
  await field('items-1-qty').fill('1.5')
  await page.getByRole('button', { name: 'Heading', exact: true }).last().click()
  await field('blocks-0-data-text').fill('Hello blocks')
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await page.getByText('The name field is required.').waitFor({ timeout: 5000 })
  await page.getByText('The qty field must be an integer.').waitFor({ timeout: 5000 })
  await field('items-1-name').fill('Ink')
  await field('items-1-qty').fill('5')
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.reload()
  await expectValue('items-0-name', 'Pen')
  await expectValue('items-1-qty', '5')
  await expectValue('blocks-0-data-text', 'Hello blocks')
})

await check('rich and markdown editors', async () => {
  await field('body_html').click()
  await page.keyboard.type('Rich words')
  await field('body_markdown').click()
  await page.keyboard.type('Plain **markdown**')
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.reload()
  await page.getByText('Rich words').first().waitFor({ timeout: 5000 })
  await page.getByText(/Plain/).first().waitFor({ timeout: 5000 })
})

await check('file uploads', async () => {
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')
  // A renderer lists the file's name as soon as it is picked, while it still uploads (Vue
  // shows "Uploading…" under it): wait for the upload to answer and finish before saving.
  const upload = (input, file) => Promise.all([
    page.waitForResponse((response) => response.url().includes('/_alfakit/uploads') && response.request().method() === 'POST', { timeout: 10000 }),
    field(input).setInputFiles(file),
  ])
  const settled = () => page.getByText('Uploading…').first().waitFor({ state: 'detached', timeout: 10000 })
  await upload('cover', { name: 'cover.png', mimeType: 'image/png', buffer: png })
  await page.getByText('cover.png').first().waitFor({ timeout: 10000 })
  await upload('attachments', { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('hello') })
  await page.getByText('notes.txt').first().waitFor({ timeout: 10000 })
  await settled()
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.reload()
  // The page renders after the load event (Inertia loads the page component on demand), so
  // reading the text at once can see an empty page on a slow machine: wait for the files.
  await page.getByText(/covers\/|\.png/).first().waitFor({ timeout: 10000 }).catch(() => { throw new Error('cover not listed after save') })
  await page.getByText(/\.txt/).first().waitFor({ timeout: 10000 }).catch(() => { throw new Error('attachment not listed after save') })
})

await check('uploads refuse forged types', async () => {
  const result = await page.evaluate(async () => {
    const element = document.querySelector('script[data-page]')
    const data = JSON.parse(element?.textContent || document.querySelector('[data-page]')?.getAttribute('data-page') || '{}')
    const find = (node) => {
      if (!node || typeof node !== 'object') return null
      if (node.type === 'FileUpload' && node.name === 'cover') return node
      for (const value of Object.values(node)) {
        const found = find(value)
        if (found) return found
      }
      return null
    }
    const cover = find(data.props)
    const body = new FormData()
    body.append('file', new File(['<script>alert(1)</script>'], 'x.html', { type: 'image/png' }))
    if (cover?.uploadPolicy) body.append('policy', cover.uploadPolicy)
    const csrf = decodeURIComponent(document.cookie.match(/XSRF-TOKEN=([^;]+)/)?.[1] ?? '')
    const response = await fetch('/admin/_alfakit/uploads', { method: 'POST', body, headers: { Accept: 'application/json', 'X-XSRF-TOKEN': csrf } })
    return { status: response.status, policy: Boolean(cover?.uploadPolicy) }
  })
  if (!result.policy) throw new Error('no upload policy on the cover field')
  if (result.status !== 422) throw new Error(`status ${result.status}`)
})

await check('icon picker searches on the server', async () => {
  await page.locator('#alfakit-icon').click()
  await page.getByRole('combobox', { name: 'Search icons' }).fill('rocket')
  await page.getByRole('option', { name: 'rocket', exact: true }).click({ timeout: 5000 })
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.reload()
  await page.getByText('rocket', { exact: true }).first().waitFor({ timeout: 5000 })
})

await check('edit and save', async () => {
  await field('summary').fill('Changed summary.')
  await page.getByRole('button', { name: 'Save changes', exact: true }).click()
  await toast('Saved')
  await page.reload()
  await expectValue('summary', 'Changed summary.')
})

await check('field action modal: live field and searchable select', async () => {
  await page.goto(`${base}/admin/posts/create`)
  await page.waitForLoadState('networkidle')
  await page.getByRole('button', { name: 'Suggest' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByText('Suggest a title', { exact: true }).first().waitFor({ timeout: 5000 })
  const refreshed = page.waitForResponse((response) => response.url().includes('/_alfakit/schema/refresh'))
  await dialog.getByLabel('Angle').fill('generics')
  await dialog.getByLabel('Angle').blur()
  const response = await refreshed
  if (response.status() !== 200) throw new Error(`refresh: ${response.status()}`)
  await page.waitForFunction(() => [...document.querySelectorAll('[role="dialog"] input')].some((input) => input.value === 'Why generics'), null, { timeout: 5000 })
  await dialog.getByRole('combobox').first().click()
  await page.getByRole('option', { name: 'Laravel', exact: true }).click({ timeout: 5000 })
  await dialog.getByRole('button', { name: 'Submit', exact: true }).click()
  await toast('Suggested a title about laravel')
})

await check('no browser errors', async () => {
  if (errors.length) throw new Error(errors.join(' | '))
})

console.log(results.join('\n'))
await browser.close()
process.exit(results.some((line) => line.startsWith('FAIL')) ? 1 : 0)
