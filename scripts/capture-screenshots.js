// 用无头浏览器逐页截图搜集通的主要界面，供 README 功能说明配图。
//
// 用法：node scripts/capture-screenshots.js <基址> <输出目录> [用户名] [口令]
// 例：node scripts/capture-screenshots.js http://127.0.0.1:8912 docs/screenshots
const { chromium } = require('playwright');
const fs = require('node:fs');
const path = require('node:path');

const BASE = process.argv[2].replace(/\/$/, '');
const OUT = process.argv[3];
const USER = process.argv[4] || 'shot-admin';
const PASS = process.argv[5] || 'demo123456';

fs.mkdirSync(OUT, { recursive: true });

const shots = [];

async function dismissOverlays(page) {
  // 首屏的赞赏提示与安全问题弹窗会挡住页面，先关掉。
  const later = page.getByRole('button', { name: '稍后再说', exact: true });
  if (await later.count()) {
    await later.click();
    await page.waitForTimeout(400);
  }
  // 赞赏横幅：README 配图不留运营横幅，关掉更干净。
  const bannerClose = page.locator('button[title="关闭"]');
  while (await bannerClose.count()) {
    await bannerClose.first().click();
    await page.waitForTimeout(300);
  }
  const close = page.locator('button[aria-label="关闭"]');
  while (await close.count()) {
    await close.first().click();
    await page.waitForTimeout(300);
  }
}

async function setDark(page, on) {
  // 服务端的 theme_mode 用户配置会覆盖本地存储，所以走真实点击切换按钮，
  // 让前后端配置一起落到目标主题。
  for (let i = 0; i < 4; i++) {
    const isDark = await page.evaluate(() => document.documentElement.classList.contains('dark'));
    if (isDark === on) break;
    await page.locator('button.ui-toggle').first().click();
    await page.waitForTimeout(500);
  }
  await dismissOverlays(page);
  await page.waitForTimeout(400);
}

async function shot(page, name, description) {
  await page.waitForTimeout(600);
  const file = path.join(OUT, name + '.png');
  await page.screenshot({ path: file });
  shots.push({ name, description, file });
  console.log('[截图] ' + name + ' — ' + description);
}

(async () => {
  const browser = await chromium.launch({
    executablePath: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    headless: true,
    args: ['--no-sandbox', '--use-mock-keychain', '--disable-gpu'],
  });
  const context = await browser.newContext({ viewport: { width: 1440, height: 960 }, deviceScaleFactor: 1 });
  const page = await context.newPage();

  // 登录
  await page.goto(BASE + '/login', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1200);
  await page.fill('input[placeholder="请输入用户名"]', USER);
  await page.fill('input[placeholder="请输入密码"]', PASS);
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await page.waitForTimeout(2000);

  const pages = [
    ['/admin', 'pc-overview', '首页统计总览'],
    ['/admin/collect', 'pc-collections', '搜集表单列表'],
    ['/admin/records', 'pc-records', '搜集记录与审核'],
    ['/admin/recycle', 'pc-recycle', '回收站'],
    ['/admin/auto-export', 'pc-export', '自动导出与邮件备份'],
    ['/admin/users', 'pc-users', '用户管理'],
    ['/admin/profile', 'pc-profile', '个人资料与安全'],
  ];

  for (const [url, name, desc] of pages) {
    await page.goto(BASE + url, { waitUntil: 'domcontentloaded' });
    await page.waitForTimeout(1400);
    await dismissOverlays(page);
    await shot(page, name, desc);
  }

  // 表单设计器
  await page.goto(BASE + '/admin/collect/edit/new', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1400);
  await dismissOverlays(page);
  await page.fill('input[placeholder="例如：队员身份信息搜集"]', '队员身份信息');
  await page.fill('input[placeholder="字段标签，例如：身份证号"]', '姓名');
  await page.fill('textarea[placeholder="告诉队员要填什么、注意事项（支持换行）"]', '请如实填写，用于现场核对。');
  await shot(page, 'pc-designer', '表单设计器');

  // 分享弹窗（填写入口 + 二维码）
  await page.goto(BASE + '/admin/collect', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1400);
  await dismissOverlays(page);
  // 挑一个正式命名的搜集做分享示例，跳过测试残留的空壳表单。
  const card = page.locator('.surface').filter({ hasText: '队员身份信息' }).first();
  if (await card.count()) {
    await card.click();
    await page.waitForTimeout(1600);
    await dismissOverlays(page);
    const share = page.getByRole('button', { name: '分享', exact: true });
    if (await share.count()) {
      await share.click();
      await page.waitForTimeout(1200);
      await shot(page, 'pc-share', '分享链接与二维码');
      await page.locator('button[aria-label="关闭"]').first().click();
      await page.waitForTimeout(400);
    }
  }

  // 公开填写页（免登录，手机视口）
  const mobile = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, deviceScaleFactor: 1 });
  const mpage = await mobile.newPage();
  await mpage.goto(BASE + '/admin/collect', { waitUntil: 'domcontentloaded' });
  await mpage.waitForTimeout(800);
  // 用第一个搜集的分享链接：先在桌面端拿 token。
  await page.goto(BASE + '/admin/collect', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1000);
  const token = await page.evaluate(async () => {
    const res = await fetch('/api/collect/collections', { headers: { Authorization: 'Bearer ' + localStorage.getItem('collect.token') } });
    const json = await res.json();
    const items = (json.data && json.data.items) || [];
    const pick = items.find((c) => c.title === '队员身份信息') || items.find((c) => c.response_count > 0) || items[0];
    return pick ? pick.token : '';
  });
  if (token) {
    await mpage.goto(BASE + '/f/' + token, { waitUntil: 'domcontentloaded' });
    await mpage.waitForTimeout(1400);
    await mpage.screenshot({ path: path.join(OUT, 'mobile-form.png') });
    shots.push({ name: 'mobile-form', description: '手机端填写页' });
    console.log('[截图] mobile-form — 手机端填写页');
  }
  // 手机端后台
  await mpage.goto(BASE + '/login', { waitUntil: 'domcontentloaded' });
  await mpage.waitForTimeout(1000);
  await mpage.fill('input[placeholder="请输入用户名"]', USER);
  await mpage.fill('input[placeholder="请输入密码"]', PASS);
  await mpage.getByRole('button', { name: '登录', exact: true }).click();
  await mpage.waitForTimeout(2200);
  await mpage.goto(BASE + '/admin/records', { waitUntil: 'domcontentloaded' });
  await mpage.waitForTimeout(1600);
  await dismissOverlays(mpage);
  await mpage.screenshot({ path: path.join(OUT, 'mobile-records.png') });
  shots.push({ name: 'mobile-records', description: '手机端记录与审核' });
  console.log('[截图] mobile-records — 手机端记录与审核');
  await mobile.close();

  // 明暗主题各来一张首页
  await page.goto(BASE + '/admin', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1200);
  await dismissOverlays(page);
  await setDark(page, true);
  await shot(page, 'pc-overview-dark', '首页统计总览（暗色）');
  await setDark(page, false);

  // 暗色的记录页也来一张。
  await page.goto(BASE + '/admin/records', { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(1300);
  await dismissOverlays(page);
  await setDark(page, true);
  await shot(page, 'pc-records-dark', '搜集记录与审核（暗色）');
  await setDark(page, false);

  await browser.close();
  fs.writeFileSync(path.join(OUT, 'index.json'), JSON.stringify(shots, null, 2));
  console.log('[截图] 完成，共 ' + shots.length + ' 张');
})().catch((err) => {
  console.error('[截图] 失败：' + err.message);
  process.exit(1);
});
