// Opens the pages a run asked for and compares what a person would see.
//
//   node .dots/verify-browser.cjs BASE_URL CHECKS_JSON OUT_DIR
//
// CHECKS_JSON is the cleaned array bin/verify-run hands to .dots/verify: {url, contains, not_contains, status}.
// Admin paths need a session, so the script logs in first when one of them is asked for. Screenshots of every
// page go to OUT_DIR next to the report. CommonJS on purpose: it finds playwright through NODE_PATH.
const { readFileSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const { chromium } = require("playwright");

async function main() {
  const [base, checksPath, outDir] = process.argv.slice(2);
  const checks = JSON.parse(readFileSync(checksPath, "utf8"));
  if (!checks.length) {
    console.log("no check given");
    return 78;
  }

  const admin = {
    email: process.env.SYLIUS_ADMIN_EMAIL || "admin@example.com",
    password: process.env.SYLIUS_ADMIN_PASSWORD || "admin",
  };

  const browser = await chromium.launch();
  const page = await browser.newPage({ ignoreHTTPSErrors: true, viewport: { width: 1400, height: 900 } });
  const failures = [];
  let done = 0;

  if (checks.some((c) => c.url.startsWith("/admin"))) {
    await page.goto(`${base}/admin/login`, { waitUntil: "domcontentloaded" });
    await page.fill('input[name="_username"], input[name="username"], input[type="email"]', admin.email);
    await page.fill('input[name="_password"], input[name="password"], input[type="password"]', admin.password);
    await Promise.all([
      page.waitForLoadState("domcontentloaded"),
      page.click('button[type="submit"], input[type="submit"]'),
    ]);
    const refused = page.url().includes("/login");
    if (refused) failures.push(`admin login refused with ${admin.email}`);
    console.log(`admin login: ${refused ? "refused" : "ok"}`);
  }

  for (const [i, check] of checks.entries()) {
    const url = base + check.url;
    let res;
    try {
      res = await page.goto(url, { waitUntil: "networkidle", timeout: 45000 });
    } catch (err) {
      failures.push(`${check.url}: ${err.message.split("\n")[0]}`);
      continue;
    }
    const text = await page.content();
    await page.screenshot({ path: join(outDir, `check-${i + 1}.png`), fullPage: true });
    done++;

    const status = res ? res.status() : 0;
    const before = failures.length;
    if (check.status && status !== check.status) failures.push(`${check.url}: ${status}, expected ${check.status}`);
    if (check.contains && !text.includes(check.contains)) failures.push(`${check.url}: missing ${JSON.stringify(check.contains)}`);
    if (check.not_contains && text.includes(check.not_contains)) failures.push(`${check.url}: found ${JSON.stringify(check.not_contains)}`);
    console.log(`${check.url}: ${status}${failures.length > before ? " FAILED" : " ok"}`);
  }

  await browser.close();
  writeFileSync(join(outDir, "checks.md"), failures.length ? failures.map((f) => `- ${f}`).join("\n") : "all checks held");
  if (!done) return 1;
  if (failures.length) {
    console.log(`\nfailures:\n${failures.join("\n")}`);
    return 1;
  }
  console.log(`\n${done} check(s) held`);
  return 0;
}

main().then((code) => process.exit(code), (err) => {
  console.error(err.message || err);
  process.exit(1);
});
