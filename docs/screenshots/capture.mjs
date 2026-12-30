// Playwright screenshot capture for docs/images.
// Runs a headless Chromium, logs in with the creds in the env, walks the UI
// and writes PNGs to docs/images (filenames match the README references).
// It only opens pages and dialogs and never sends a form except the login.
// The pictures need the clients of demo.py, which starts this script five times:
// UI_SECOND=1 takes the pictures of the two factor mode and of the monitor,
// which needs up to two minutes to show the clients. UI_SECOND=2 takes the ones
// with a signer, UI_SECOND=3 the one with a signer on another machine,
// UI_SECOND=4 the one with OpenID. Otherwise it takes all others.
//
// Usage (from docs/screenshots/):
//   npm install
//   UI_URL=http://localhost:8080 UI_USER=admin UI_PASS=secret node capture.mjs
//
// Or drop an .env file next to this script (see .env.example).

import { chromium } from 'playwright';
import { mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';
import { readFileSync, existsSync } from 'node:fs';

const __dirname = dirname(fileURLToPath(import.meta.url));
const outDir = resolve(__dirname, '..', 'images');
await mkdir(outDir, { recursive: true });

// Minimal .env loader so this script has no extra deps beyond playwright.
const envFile = resolve(__dirname, '.env');
if (existsSync(envFile)) {
  for (const line of readFileSync(envFile, 'utf8').split('\n')) {
    const m = line.match(/^\s*([A-Z_][A-Z0-9_]*)\s*=\s*(.*)\s*$/);
    if (m && !(m[1] in process.env)) process.env[m[1]] = m[2].replace(/^["']|["']$/g, '');
  }
}

const UI_URL = process.env.UI_URL || 'http://localhost:8080';
const UI_USER = process.env.UI_USER;
const UI_PASS = process.env.UI_PASS;
if (!UI_USER || !UI_PASS) {
  console.error('Set UI_USER and UI_PASS (env or docs/screenshots/.env).');
  process.exit(1);
}

const row = name => `tr:has(a[href="/certificates/${name}"])`;
const openDialog = (target, fields = {}) => async page => {
  await page.locator(`[data-target="${target}"]`).first().click();
  await page.locator(`${target}.show`).waitFor();
  for (const [field, value] of Object.entries(fields)) await page.fill(`${target} [name="${field}"]`, value);
};

// Each view produces one PNG of the full page, or of the window behind a dialog. Options:
//   open    runs before the picture, for example to open a dialog
//   mark    elements that get a numbered frame
//   part    only the area of these elements
//   dark    dark theme
const views = [
  { file: 'Login', path: '/login' },
  { file: 'Home', path: '/' },
  { file: 'Home-dark', path: '/', dark: true },
  { file: 'Certs', path: '/certificates' },
  { file: 'Create-Cert', path: '/certificates', open: openDialog('#modal-default') },
  { file: 'Certs-Details_OK', path: '/certificates', open: openDialog('#Alice-modal') },
  { file: 'Certs-Details-Expire', path: '/certificates', open: openDialog('#Dormouse-modal') },
  { file: 'New_Client', path: '/certificates',
    open: openDialog('#modal-default', { Name: 'Cheshire-Cat', otherip: '10.0.70.110' }) },
  { file: 'Ranges', path: '/ranges' },
  { file: 'Change-IP', path: '/certificates/address/The-Mad-Hatter' },
  { file: 'New_Client_download', path: '/certificates', part: ['.card:has(table)'], mark: [`${row('Alice')} td a`] },
  { file: 'Cert-Renew.01', path: '/certificates', part: ['.card:has(table)'],
    mark: [`${row('The-Mad-Hatter')} form[action*="/renew/"] button`] },
  { file: 'Revoke', path: '/certificates', part: ['.card:has(table)'],
    mark: [`${row('The-Mad-Hatter')} form[action*="/revoke/"] button`, `${row('White-Rabbit')} form[action*="/burn/"] button`] },
  { file: 'Restart', path: '/certificates', part: ['.card:has(form[action$="/restart"])'] },
  { file: 'Monitor', path: '/monitor', second: true },
  // The first lines of the log name the kernel of this computer
  { file: 'Logs', path: '/logs', open: page => page.$eval('.ace_editor', log => ace.edit(log).scrollToLine(Infinity)) },
  { file: 'Config', path: '/settings' },
  { file: 'Server-config', path: '/ov/config' },
  { file: 'Server-config-edit', path: '/ov/config', open: openDialog('#config-view-modal') },
  { file: 'ClientConf', path: '/ov/clientconfig' },
  { file: 'ext_serv_ip1', path: '/', part: ['.brand-link', '.nav-sidebar'], mark: ['.nav-link[href="/ov/clientconfig"]'] },
  { file: 'ext_serv_ip2', path: '/ov/clientconfig', part: ['.content .card-header', '.form-group:has(#OpenVpnServerPort)'],
    mark: ['#ServerAddress', '#OpenVpnServerPort'] },
  { file: 'EasyRsaVars', path: '/easyrsa/config' },
  { file: 'EasyRsaVars-View', path: '/easyrsa/config', open: openDialog('#easyrsa-view-modal') },
  { file: 'Maintenance', path: '/dangerzone' },
  { file: 'Profile', path: '/profile' },
  { file: 'ProfileAdmin', path: '/profile', open: page => page.click('.user-menu > a'),
    mark: ['.user-menu > a', '.user-menu a[href="/profile"]', 'a[href="#tab_2"]', 'a[href="#tab_3"]'] },
  { file: 'ProfileCreate', path: '/profile', open: page => page.click('a[href="#tab_2"]') },
  { file: 'ProfileManage', path: '/profile', open: page => page.click('a[href="#tab_3"]') },
  { file: 'TwoFactor', path: '/2fa' },
  { file: '2FA-Cert-Create', path: '/certificates', second: true,
    open: openDialog('#modal-default', { Name: 'Cheshire-Cat', TFAName: 'cheshire-cat@example.org' }) },
  { file: 'Signer', path: '/dangerzone', second: 2 },
  { file: 'OpenID', path: '/profile', second: 4,
    open: async page => { await page.click('a[href="#tab_2"]'); await page.check('#method-openid'); } },
  { file: 'SignerRemote', path: '/', second: 3, mark: ['.info-box:has(.fingerprint)'] },
  { file: '2FA-Cert-details', path: '/certificates', second: true, open: openDialog('#Alice-modal') },
];

// Draws frames over the page, numbered if there is more than one
async function mark(page, selectors) {
  for (const [index, selector] of selectors.entries()) {
    const box = await page.locator(selector).first().boundingBox();
    await page.evaluate(({ box, label }) => {
      const [left, top] = [Math.max(box.x - 5, 0), Math.max(box.y - 5, 0)];
      const [right, bottom] = [Math.min(box.x + box.width + 5, innerWidth), box.y + box.height + 5];
      const frame = document.createElement('div');
      frame.style.cssText = `position:absolute;z-index:9999;border:3px solid #dc2626;border-radius:8px;pointer-events:none;
        left:${left}px;top:${top}px;width:${right - left}px;height:${bottom - top}px`;
      if (label) {
        frame.innerHTML = `<span style="position:absolute;left:-14px;top:${Math.max(-14, -3 - top)}px;width:22px;height:22px;
          border-radius:50%;background:#dc2626;color:#fff;font:bold 14px/22px sans-serif;text-align:center">${label}</span>`;
      }
      document.body.append(frame);
    }, { box, label: selectors.length > 1 ? index + 1 : 0 });
  }
}

async function capture(page, view) {
  await page.emulateMedia({ colorScheme: view.dark ? 'dark' : 'light', reducedMotion: 'reduce' });
  await page.setViewportSize({ width: WIDTH, height: 760 });
  await page.goto(UI_URL + view.path);
  await page.waitForLoadState('networkidle');
  if (view.open) {
    await view.open(page);
    await page.waitForTimeout(400); // end of the fade-in
  }
  // The window grows to the dialog or the page, because the menu is only as high as the window
  const height = await page.evaluate(() => {
    const dialog = document.querySelector('.modal.show .modal-content');
    return Math.max(innerHeight, dialog ? dialog.getBoundingClientRect().bottom + 30 : document.documentElement.scrollHeight);
  });
  await page.setViewportSize({ width: WIDTH, height: Math.ceil(height) });
  if (view.mark) await mark(page, view.mark);
  const options = { path: resolve(outDir, `OpenVPN-UI-${view.file}.png`), animations: 'disabled' };
  if (view.part) {
    const boxes = await Promise.all(view.part.map(selector => page.locator(selector).first().boundingBox()));
    const [x, y] = ['x', 'y'].map(side => Math.max(Math.min(...boxes.map(box => box[side])) - 8, 0));
    const end = (side, size) => Math.max(...boxes.map(box => box[side] + box[size])) + 8;
    options.clip = { x, y, width: end('x', 'width') - x, height: end('y', 'height') - y };
  }
  await page.screenshot(options);
  console.log(`  wrote OpenVPN-UI-${view.file}.png`);
}

const WIDTH = 1280;
const browser = await chromium.launch();
const context = await browser.newContext({ deviceScaleFactor: 1.5, locale: 'en-US' });
const page = await context.newPage();

const selected = views.filter(view => Number(view.second || 0) === Number(process.env.UI_SECOND || 0));
for (const view of selected.filter(view => view.path === '/login')) await capture(page, view);

await page.goto(`${UI_URL}/login`);
await page.fill('input[name="login"]', UI_USER);
await page.fill('input[name="password"]', UI_PASS);
await Promise.all([
  page.waitForURL(url => !url.pathname.startsWith('/login'), { timeout: 10_000 }),
  page.click('button[type="submit"]'),
]);
for (const view of selected.filter(view => view.path !== '/login')) await capture(page, view);

await browser.close();
console.log(`\nDone. ${selected.length} screenshots in ${outDir}`);
