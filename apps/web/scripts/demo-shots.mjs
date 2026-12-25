// Playwright screenshots of the web demo (tools/demo/run.sh runs it against `smithy daemon --demo`):
// first run, a session started from the home, its question answered, then the phone's width.
// Waits on what a person reads, never networkidle: the event stream keeps the network busy.
// Usage: node scripts/demo-shots.mjs <url-with-#token> <repo-dir> <out-dir>
import { chromium } from "playwright";

const [url, repo, out] = process.argv.slice(2);
if (!url || !repo || !out) {
  console.error("usage: node scripts/demo-shots.mjs <url> <repo-dir> <out-dir>");
  process.exit(2);
}
// DEMO_CHROME: a browser already installed (e.g. Chrome) instead of Playwright's own chromium.
const browser = await chromium.launch(process.env.DEMO_CHROME ? { executablePath: process.env.DEMO_CHROME } : {});
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, colorScheme: "dark" });
  page.setDefaultTimeout(20000);
  const shot = async (name) => {
    // What came in stands still for the picture.
    await page.waitForTimeout(1600);
    await page.screenshot({ path: `${out}/${name}.png` });
  };
  await page.goto(url, { waitUntil: "domcontentloaded" });
  // With no agent chosen yet, the app opens on Settings with the agents it found.
  await page.getByText("ready", { exact: true }).first().waitFor();
  await shot("web-firstrun-1440");
  await page.evaluate(
    async ([token, dir]) => {
      const say = (method, path, body) =>
        fetch(path, {
          method,
          headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }).then((r) => {
          if (!r.ok) throw new Error(`${path}: ${r.status}`);
        });
      await say("PUT", "/v1/setup/default", { agent: "claude" });
      await say("POST", "/v1/projects", { dir });
    },
    [url.split("token=")[1], repo],
  );
  await page.evaluate(() => (location.hash = "#/new"));
  await page.reload({ waitUntil: "domcontentloaded" });
  // The first questions, answered as somebody new does.
  await page.getByLabel("Your name").waitFor();
  await shot("web-welcome-1440");
  await page.getByLabel("Your name").fill("Sam");
  await page.keyboard.press("Enter");
  await page.getByRole("radio").first().click();
  await shot("web-talk-1440");
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByLabel("What you work on").waitFor();
  await page.getByRole("button", { name: "Skip" }).click();
  const box = page.locator(".comp textarea").first();
  await box.waitFor();
  await shot("web-new-1440");
  await box.fill("add a health endpoint with a test");
  await box.press("Enter");
  const decision = page.locator(".dec.card").first();
  await decision.waitFor();
  await shot("web-session-1440");
  await decision.getByRole("button", { name: /commit/i }).click();
  await decision.waitFor({ state: "hidden" });
  await shot("web-answered-1440");
  await page.setViewportSize({ width: 390, height: 844 });
  await shot("web-phone-390");
} catch (e) {
  await browser
    .contexts()[0]
    ?.pages()[0]
    ?.screenshot({ path: `${out}/failed.png` })
    .catch(() => {});
  throw e;
} finally {
  await browser.close();
}
