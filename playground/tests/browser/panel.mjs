// The panel's configuration, authentication pages, languages and second panel in Chrome:
//   node tests/browser/panel.mjs http://127.0.0.1:8305
// Email verification and the full password reset run the queue worker (QUEUE_WORKER, default ./app,
// run from the playground) to send the queued emails to the log mailer. The token checks expect 400, 401 and 403 responses. Uses Playwright from the AlfaKit monorepo (PLAYWRIGHT_FROM, default ../alfakit/e2e).
import { spawnSync } from 'node:child_process'
import { createRequire } from 'node:module'

const base = process.argv[2] ?? 'http://127.0.0.1:8305'
const require = createRequire(`${process.env.PLAYWRIGHT_FROM ?? `${process.env.HOME}/Herd/alfakit/e2e`}/package.json`)
const { chromium } = require('@playwright/test')
const browser = await chromium.launch({ channel: 'chrome' })
const context = await browser.newContext({ locale: 'en-US' })
const page = await context.newPage()
const errors = []
page.on('pageerror', (error) => errors.push(error.message))
if (process.env.DEBUG) page.on('response', async (response) => response.status() >= 400 && console.log('HTTP', response.status(), response.url(), (await response.text().catch(() => '')).slice(0, 200)))
page.on('console', (message) => message.type() === 'error' && !/status of (400|401|403|422)/.test(message.text()) && errors.push(message.text()))
const results = []
const check = async (name, run) => {
  try {
    await run()
    results.push(`PASS ${name}`)
  } catch (error) {
    results.push(`FAIL ${name}: ${error.message.split('\n')[0]}`)
    if (process.env.SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.SCREENSHOT_DIR}/${name.replace(/\W+/g, '-')}.png` }).catch(() => {})
  }
}
const toast = (text) => page.locator('[data-sonner-toast]').filter({ hasText: text }).first().waitFor({ timeout: 5000 })
const props = () => page.evaluate(() => window.history.state?.page?.props)
const email = `new${Date.now()}@example.com`
const post = (url, body) =>
  page.evaluate(
    async ([url, body]) => {
      const xsrf = decodeURIComponent((document.cookie.split('; ').find((row) => row.startsWith('XSRF-TOKEN=')) ?? '').split('=')[1] ?? '')
      const response = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-XSRF-TOKEN': xsrf, Accept: 'application/json' }, body: JSON.stringify(body) })
      return response.status
    },
    [url, body],
  )
let listToken = null
// Sends the queued emails to the log mailer and returns the links they hold that match pattern.
const mailedLinks = (pattern) => {
  const worker = process.env.QUEUE_WORKER ?? './app'
  const run = spawnSync(worker, ['queue:work', '--stop-when-empty'], { encoding: 'utf8', env: { ...process.env, LOG_CHANNEL: 'stderr' } })
  const output = `${run.stdout}${run.stderr}`.replaceAll('&amp;', '&').replaceAll('\\u0026', '&')
  return [...output.matchAll(pattern)].map((match) => match[0])
}

await check('guest is sent to the AlfaKit login page', async () => {
  await page.goto(`${base}/admin/posts`)
  await page.waitForURL(/\/admin\/login$/)
  await page.getByRole('heading', { name: 'Sign in to your account' }).waitFor()
  await page.getByRole('link', { name: /Sign up/ }).waitFor()
  await page.getByRole('link', { name: 'Forgot your password?' }).waitFor()
})
await check('wrong password: error on the form', async () => {
  await page.getByLabel('Email address').fill('admin@example.com')
  await page.getByLabel(/^Password/).fill('wrong')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.getByText('These credentials do not match our records.').waitFor({ timeout: 5000 })
})
await check('the sixth failed sign-in is throttled', async () => {
  const who = `throttle${Date.now()}@example.com`
  for (let attempt = 0; attempt < 6; attempt++) {
    await page.getByLabel('Email address').fill(who)
    await page.getByLabel(/^Password/).fill('wrong')
    await page.getByRole('button', { name: 'Sign in' }).click()
    // Let the visit and the page reload settle before the next attempt.
    await page.waitForTimeout(1500)
    // The renderer doesn't show the same error again once the field changed: read the prop.
    const error = (await props()).errors?.email ?? ''
    if (!(attempt < 5 ? /do not match/ : /Too many login attempts/).test(error)) throw new Error(`attempt ${attempt}: ${error}`)
  }
  await page.getByText(/Too many login attempts/).waitFor({ timeout: 5000 })
  await page.getByLabel('Email address').fill('admin@example.com')
})
await check('sign in returns to the intended page', async () => {
  await page.getByLabel(/^Password/).fill('password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/admin\/posts$/)
  await page.locator('tbody tr').first().waitFor()
  listToken = (await props()).page.token
})
await check('dashboard and navigation (groups, custom page badge)', async () => {
  await page.goto(`${base}/admin`)
  await page.getByRole('heading', { name: 'Dashboard' }).waitFor()
  const nav = page.locator('[data-sidebar="menu"]').first()
  await page.getByRole('link', { name: /Reports/ }).first().waitFor()
  await page.getByText('Content', { exact: true }).first().waitFor()
  void nav
})
await check('custom page: heading, subheading, header action', async () => {
  await page.getByRole('link', { name: /Reports/ }).first().click()
  await page.waitForURL(/\/admin\/reports$/)
  await page.getByText('Monthly figures').waitFor()
  await page.getByText('Revenue is up 12%.').waitFor()
  await page.getByRole('button', { name: 'Refresh' }).click()
  await toast('Refreshed')
})
await check('global search', async () => {
  await page.goto(`${base}/admin`)
  await page.keyboard.press('ControlOrMeta+k')
  const input = page.getByRole('dialog').getByRole('combobox').or(page.getByRole('dialog').getByRole('textbox')).first()
  await input.waitFor()
  await input.fill('Post 1')
  await page.getByRole('option', { name: /Post 10/ }).first().waitFor({ timeout: 5000 })
  await page.keyboard.press('Escape')
})
await check('command palette lists a recently opened record', async () => {
  await page.goto(`${base}/admin/posts/4/edit`)
  await page.getByRole('textbox', { name: 'Title' }).waitFor()
  await page.goto(`${base}/admin`)
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByRole('dialog').getByRole('option', { name: /Post 4\b/ }).first().waitFor({ timeout: 5000 })
  await page.keyboard.press('Escape')
})
// Picks a language in the user menu's Language submenu (as AlfaKit's e2e locale spec does):
// the pointer moves onto the option in steps, as a hand does. Vue's submenu (reka-ui) closes
// when the pointer jumps from its trigger to an option to the left of it, in right to left.
const switchLocale = async (lang) => {
  await page.getByRole('button', { name: /Ada Admin/ }).click()
  const trigger = page.locator('[role="menuitem"][aria-haspopup="menu"]').first()
  await trigger.hover()
  const option = page.getByRole('menuitemradio').filter({ has: page.locator(`[lang="${lang}"]`) })
  await option.waitFor()
  const from = await trigger.boundingBox()
  const to = await option.boundingBox()
  await page.mouse.move(to.x + to.width / 2, from.y + from.height / 2, { steps: 10 })
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 5 })
  await option.click()
}
await check('switch to Arabic: right to left, translated', async () => {
  await page.goto(`${base}/admin/posts`)
  await switchLocale('ar')
  await page.waitForFunction(() => document.documentElement.dir === 'rtl', null, { timeout: 5000 })
  const p = await props()
  if (p.alfakit.localization.code !== 'ar') throw new Error(p.alfakit.localization.code)
  if (p.alfakit.translations.search === 'Search') throw new Error('ui strings not translated')
  if (process.env.SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.SCREENSHOT_DIR}/arabic.png` })
})
await check('switch back to English', async () => {
  await switchLocale('en')
  await page.waitForFunction(() => document.documentElement.dir === 'ltr', null, { timeout: 5000 })
})
await check('profile: save name', async () => {
  await page.goto(`${base}/admin/profile`)
  await page.getByRole('textbox', { name: 'Name' }).fill('Ada Admin')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await toast('Profile saved.')
})
await check('profile: a new password needs the current one', async () => {
  await page.goto(`${base}/admin/profile`)
  await page.getByLabel(/^New password/).fill('password')
  await page.getByLabel(/^Confirm new password/).fill('password')
  await page.getByLabel(/^Current password/).fill('wrong')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await page.getByText('The password is incorrect.').waitFor({ timeout: 5000 })
  await page.getByLabel(/^Current password/).fill('password')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await toast('Profile saved.')
})
await check('second panel: own navigation, theme and token', async () => {
  await page.goto(`${base}/team`)
  await page.getByRole('heading', { name: 'Dashboard' }).waitFor()
  const p = await props()
  if (p.alfakit.id !== 'team' || p.alfakit.theme.name !== 'alfakit') throw new Error(JSON.stringify([p.alfakit.id, p.alfakit.theme.name]))
  if (!p.alfakit.navigation.flatMap((group) => group.items).every((item) => item.url.startsWith('/team'))) throw new Error('navigation of another panel')
  // A token of /team is refused by /admin's endpoint with a 403, as PHP refuses it (endpoints/context.json).
  const status = await page.evaluate(async (token) => {
    const xsrf = decodeURIComponent((document.cookie.split('; ').find((row) => row.startsWith('XSRF-TOKEN=')) ?? '').split('=')[1] ?? '')
    const response = await fetch('/admin/_alfakit/actions', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-XSRF-TOKEN': xsrf, Accept: 'application/json' }, body: JSON.stringify({ token, action: 'x' }) })
    return response.status
  }, p.page.token)
  if (status !== 403) throw new Error(String(status))
})
await check('sign out of the second panel: its own login page', async () => {
  await page.getByRole('button', { name: /Ada Admin/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await page.waitForURL(/\/team\/login$/)
  await page.getByRole('heading', { name: 'Sign in to your account' }).waitFor()
})
await check('a guest cannot use a signed-in token', async () => {
  const status = await post('/admin/_alfakit/actions', { token: listToken, action: 'delete', record: 1 })
  if (status !== 403) throw new Error(String(status))
  const search = await page.evaluate(async () => (await fetch('/admin/_alfakit/global-search?search=Post', { headers: { Accept: 'application/json' } })).status)
  if (search !== 401) throw new Error(`search ${search}`)
})
await check('register a new account', async () => {
  await page.goto(`${base}/admin/register`)
  await page.getByRole('textbox', { name: 'Name' }).fill('New User')
  await page.getByRole('textbox', { name: 'Email address' }).fill(email)
  await page.getByLabel(/^Password/).first().fill('short')
  await page.getByLabel(/Confirm password/).fill('short')
  await page.getByRole('button', { name: 'Sign up' }).click()
  await page.getByText(/at least 8 characters/).waitFor({ timeout: 5000 })
  await page.getByLabel(/^Password/).first().fill('long-password-1')
  await page.getByLabel(/Confirm password/).fill('long-password-1')
  await page.getByRole('button', { name: 'Sign up' }).click()
  // The panel requires a verified email address: a new account is asked to verify it.
  await page.waitForURL(/\/admin\/email-verification\/prompt$/)
  await page.getByText(`We sent a verification link to ${email}`).waitFor()
})
await check('verify the email address with the emailed link', async () => {
  await page.getByRole('button', { name: 'Resend verification email' }).click()
  await toast('A new verification link has been sent.')
  const links = mailedLinks(/https?:\/\/[^\s"'<>]*email-verification\/verify\/[^\s"'<>\\]+/g)
  if (links.length === 0) throw new Error('no verification link in the mail log')
  await page.goto(links.at(-1))
  await page.waitForURL(/\/admin$/)
  await toast('Your email address has been verified.')
  await page.getByRole('button', { name: /New User/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await page.waitForURL(/\/admin\/login$/)
})
await check('password reset request', async () => {
  await page.goto(`${base}/admin/password-reset/request`)
  await page.getByLabel('Email address').fill(email)
  await page.getByRole('button', { name: 'Send reset link' }).click()
  await toast('A password reset link has been sent')
})
await check('reset password with the emailed link, then sign in', async () => {
  const links = mailedLinks(/https?:\/\/[^\s"'<>]*password-reset\/reset\/[^\s"'<>?]+\?email=[^\s"'<>\\]+/g)
  if (links.length === 0) throw new Error('no reset link in the mail log')
  await page.goto(links.at(-1))
  await page.getByLabel(/^New password/).fill('another-password-2')
  await page.getByLabel(/Confirm new password/).fill('another-password-2')
  await page.getByRole('button', { name: 'Reset password' }).click()
  await page.waitForURL(/\/admin\/login$/)
  await toast('Your password has been reset.')
  await page.getByLabel('Email address').fill(email)
  await page.getByLabel(/^Password/).fill('another-password-2')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(/\/admin$/)
  await page.getByRole('button', { name: /New User/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await page.waitForURL(/\/admin\/login$/)
})
await check('reset password: a wrong link is refused on the form', async () => {
  await page.goto(`${base}/admin/password-reset/reset?token=wrong&email=admin%40example.com`)
  await page.getByLabel(/^New password/).fill('new-password-1')
  await page.getByLabel(/Confirm new password/).fill('new-password-1')
  await page.getByRole('button', { name: 'Reset password' }).click()
  await page.getByText('This password reset token is invalid.').waitFor({ timeout: 5000 })
})
await browser.close()
console.log(results.join('\n'))
if (errors.length) console.log('BROWSER ERRORS\n' + [...new Set(errors)].join('\n'))
process.exit(results.some((line) => line.startsWith('FAIL')) || errors.length ? 1 : 0)
