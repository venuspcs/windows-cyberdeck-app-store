import { chromium } from '/tmp/rv-final-test/asar-x64/node_modules/playwright-core/index.mjs';
import fs from 'fs';
const url = fs.readFileSync(process.argv[2], 'utf8').trim();
const out = process.argv[3];
fs.mkdirSync(out, { recursive: true });
const b = await chromium.launch({ executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] });
const report = [];
async function page(theme, w, h) {
  const ctx = await b.newContext({ viewport: { width: w, height: h }, colorScheme: theme });
  const p = await ctx.newPage();
  const errs = [];
  p.on('console', m => { if (m.type() === 'error') errs.push('console: ' + m.text()); });
  p.on('pageerror', e => errs.push('pageerror: ' + e.message));
  p.on('response', r => { if (r.status() >= 400) errs.push('http ' + r.status() + ' ' + r.url()); });
  await p.goto(url, { waitUntil: 'networkidle' });
  await p.selectOption('#theme-select', theme);
  await p.waitForTimeout(400);
  return { p, ctx, errs };
}
async function shot(p, name) { await p.screenshot({ path: out + '/' + name + '.png' }); }
async function info(p) {
  return p.evaluate(() => ({
    h1: document.querySelector('h1')?.textContent, theme: document.documentElement.getAttribute('data-theme'),
    hscroll: document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    banner: !!document.querySelector('.os-banner'), switchCard: !!document.querySelector('#switch-card'),
    cards: document.querySelectorAll('.card').length,
    iconsNoBg: [...document.querySelectorAll('.appicon')].filter(e => getComputedStyle(e).backgroundColor === 'rgba(0, 0, 0, 0)').length,
    donate: /donat|contribut/i.test(document.body.innerText),
  }));
}
for (const theme of ['light', 'dark']) {
  for (const [w, h, tag] of [[1280, 860, '1280'], [900, 800, '900']]) {
    const { p, ctx, errs } = await page(theme, w, h);
    const sfx = theme + '-' + tag;
    report.push({ view: 'start', sfx, ...(await info(p)) });
    await shot(p, 'about-' + sfx);
    const openBrowse = await p.$('button:has-text("Open Browse")');
    if (openBrowse) await openBrowse.click(); else await p.click('[data-nav="browse"]');
    await p.waitForTimeout(400);
    report.push({ view: 'browse', sfx, ...(await info(p)) });
    await shot(p, 'browse-' + sfx);
    await p.click('[data-nav="cat-cyberdeck"]'); await p.waitForTimeout(400);
    report.push({ view: 'cyberdeck', sfx, ...(await info(p)), ids: await p.$$eval('.card', cs => cs.map(c => c.dataset.id)) });
    await shot(p, 'cyberdeck-' + sfx);
    await p.click('[data-nav="cat-utilities"]'); await p.waitForTimeout(400);
    report.push({ view: 'utilities', sfx, ...(await info(p)) });
    await shot(p, 'utilities-' + sfx);
    await p.click('.card[data-id="7zip.7zip"]'); await p.waitForTimeout(400);
    report.push({ view: 'winget-detail', sfx, ...(await info(p)) });
    await shot(p, 'winget-detail-' + sfx);
    await p.click('#switch-card'); await p.waitForTimeout(400);
    report.push({ view: 'cyberdeck-os', sfx, ...(await info(p)) });
    await shot(p, 'cyberdeck-os-' + sfx);
    await p.click('[data-nav="updates"]'); await p.waitForTimeout(600);
    report.push({ view: 'updates', sfx, ...(await info(p)) });
    await shot(p, 'updates-' + sfx);
    await p.fill('#search', 'vault'); await p.waitForTimeout(500);
    report.push({ view: 'search', sfx, ...(await info(p)) });
    await shot(p, 'search-' + sfx);
    await p.click('[data-nav="library"]'); await p.waitForTimeout(400);
    report.push({ view: 'library', sfx, ...(await info(p)) });
    await shot(p, 'library-' + sfx);
    report.push({ view: 'errors', sfx, errs });
    await ctx.close();
  }
}
// narrow 480 and 320 checks
for (const theme of ['light', 'dark']) {
  const { p, ctx } = await page(theme, 375, 800);
  await p.click('[data-nav="browse"]'); await p.waitForTimeout(300);
  report.push({ view: 'browse', sfx: theme + '-375', ...(await info(p)) });
  await shot(p, 'browse-' + theme + '-375');
  await ctx.close();
}
fs.writeFileSync(out + '/report.json', JSON.stringify(report, null, 1));
console.log(JSON.stringify(report.map(r => r.view === 'errors' ? r : { v: r.view, s: r.sfx, h1: r.h1, t: r.theme, hs: r.hscroll, cards: r.cards, nobg: r.iconsNoBg, donate: r.donate })));
await b.close();
