// v4.15.3 真浏览器烟测：验证本次改动页面不白屏、关键控件存在。
// 用法：node tests/qa_v4153_ui.mjs（需 8001 隔离实例在跑）
// 优化：只登录一次拿 storageState，所有页面复用，避免登录限流（5 次/分钟）。
import { chromium } from 'file:///C:/Users/QBZ95/.workbuddy/binaries/node/workspace/node_modules/playwright-core/index.mjs';

const BASE = 'http://127.0.0.1:8001';
const CHROME = 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe';
const results = [];
function ok(name, pass, detail = '') {
  results.push({ name, pass, detail });
  console.log(`${pass ? '✓' : '✗'} ${name}${detail ? ' — ' + detail : ''}`);
}

async function withPage(fn, state) {
  const browser = await chromium.launch({ executablePath: CHROME, headless: true, args: ['--no-sandbox'] });
  try {
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, storageState: state });
    const page = await ctx.newPage();
    await fn(page);
  } finally {
    await browser.close();
  }
}

// UI 登录一次（JWT 绑设备指纹，必须浏览器内登录），返回 storageState 供后续复用。
async function doLogin() {
  const browser = await chromium.launch({ executablePath: CHROME, headless: true, args: ['--no-sandbox'] });
  try {
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const page = await ctx.newPage();
    await page.goto(`${BASE}/login`, { waitUntil: 'domcontentloaded' });
    await page.waitForTimeout(800);
    await page.locator('input[placeholder="请输入邮箱"]').fill('admin@nvs.local');
    await page.locator('input[placeholder="请输入密码"]').fill('NTsuper123456');
    await page.locator('button:has-text("登录")').last().click();
    await page.waitForURL((u) => !u.pathname.includes('/login'), { timeout: 20000 }).catch(() => {});
    await page.waitForTimeout(500);
    return await ctx.storageState();
  } finally {
    await browser.close();
  }
}

const state = await doLogin();
console.log('登录态已获取\n');

const pages = [
  { path: '/admin/selfhost/direct-routes', name: '端口直派页', checks: [
      ['标题', 'text=端口直派'],
      ['外人可见列', 'th:has-text("外人可见")'],
      ['新建按钮', 'button:has-text("新建指派")'],
  ]},
  { path: '/admin/selfhost/routes', name: '反向代理页', checks: [
      ['标题', 'text=反向代理管理'],
      ['外人可见列', 'th:has-text("外人可见")'],
      ['编辑按钮', 'th:has-text("操作")'],
  ]},
  { path: '/admin/selfhost/usage', name: '用量页', checks: [
      ['标题', 'text=自托管用量与空间隔离'],
      ['统计卡-项目数', 'text=项目数'],
      ['统计卡-总请求数', 'text=总请求数'],
      ['刷新按钮', 'button:has-text("刷新")'],
  ]},
];

for (const p of pages) {
  await withPage(async (page) => {
    try {
      await page.goto(`${BASE}${p.path}`, { waitUntil: 'domcontentloaded' });
      await page.waitForTimeout(1000);
      const bodyText = await page.locator('body').innerText();
      ok(`${p.name} 非白屏`, bodyText.length > 200, `body ${bodyText.length} 字`);
      for (const [label, sel] of p.checks) {
        ok(`${p.name} ${label}`, (await page.locator(sel).count()) > 0);
      }
    } catch (e) {
      ok(`${p.name} 加载`, false, String(e).slice(0, 150));
    }
  }, state);
}

// 编辑器外部 AI 小窗
await withPage(async (page) => {
  try {
    await page.goto(`${BASE}/author/blog/new`, { waitUntil: 'domcontentloaded' });
    await page.waitForTimeout(1500);
    const bodyText = await page.locator('body').innerText();
    ok('博客编辑器 非白屏', bodyText.length > 200, `body ${bodyText.length} 字`);
    const aiBtn = page.locator('button:has-text("AI 写作")').first();
    if (await aiBtn.count()) {
      await aiBtn.click();
      await page.waitForTimeout(500);
      const extTab = page.locator('button:has-text("外部 AI 小窗")');
      ok('AI 浮层外部小窗 tab', (await extTab.count()) > 0);
      if (await extTab.count()) {
        await extTab.click();
        await page.waitForTimeout(500);
        ok('外部 AI iframe 面板', (await page.locator('iframe[title="外部 AI 小窗"]').count()) > 0);
        ok('放回编辑器按钮', (await page.locator('button:has-text("放回编辑器")').count()) > 0);
      }
    } else {
      ok('博客编辑器 AI 写作入口', false, '未找到 AI 写作按钮');
    }
  } catch (e) {
    ok('博客编辑器 加载', false, String(e).slice(0, 150));
  }
}, state);

const failed = results.filter((r) => !r.pass);
console.log(`\n总计 ${results.length}，通过 ${results.length - failed.length}，失败 ${failed.length}`);
process.exit(failed.length ? 1 : 0);
