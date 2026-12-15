// Time a real HTMLVideoElement. Only the link limits are simulated.
import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { writeFileSync } from "node:fs";
import assert from "node:assert/strict";

const rounds = Number(process.argv[2] ?? 1);
assert(Number.isInteger(rounds) && rounds > 0);
const server = spawn("./dist/LoadBoost.exe", ["-open=false"], {
  stdio: ["ignore", "pipe", "inherit"],
});
let browser;
try {
  const url = (await once(server.stdout, "data"))[0]
    .toString()
    .match(/http:\/\/\S+/)[0];
  const channel =
    process.env.BROWSER_CHANNEL ||
    (process.platform === "win32" ? "msedge" : "chrome");
  browser = await chromium.launch({ channel, headless: true });
  const report = {
    channel,
    version: browser.version(),
    platform: process.platform,
    limitMbps: 0.8,
    runs: [],
  };
  const modes = ["Single", "Boost", "Shared"];
  for (let round = 0; round < rounds; round++) {
    for (let j = 0; j < 3; j++) {
      const mode = modes[(j + round) % 3];
      const page = await browser.newPage({
        viewport: { width: 1440, height: 960 },
      });
      page.on("pageerror", (err) => console.error(err));
      const parts = new Map();
      page.on("response", (res) => {
        const match = res.url().match(/\/part\/(\d+)$/);
        if (match)
          parts.set(Number(match[1]), Number(res.headers()["content-length"]));
      });
      await page.goto(url);
      if (mode === "Single")
        await page.locator("label:has([value=single])").click();
      if (mode === "Shared") await page.check("#shared");
      await page.evaluate(() => {
        const v = document.getElementById("video");
        v.muted = true;
        const trace = (window.trace = {
          startupMs: null,
          stalls: 0,
          waitMs: 0,
        });
        let start, waiting;
        const ms = () => Math.round(performance.now() - start);
        document.querySelector("#play").addEventListener(
          "click",
          () => {
            start = performance.now();
          },
          { capture: true },
        );
        v.addEventListener("playing", () => {
          trace.startupMs ??= ms();
          if (waiting != null) {
            trace.waitMs += ms() - waiting;
            waiting = null;
          }
        });
        v.addEventListener("waiting", () => {
          if (
            trace.startupMs !== null &&
            !v.paused &&
            !v.seeking &&
            !v.ended &&
            waiting == null
          ) {
            trace.stalls++;
            waiting = ms();
          }
        });
        v.addEventListener(
          "ended",
          () => {
            trace.elapsedMs = ms();
            trace.seconds = v.currentTime;
            trace.width = v.videoWidth;
            trace.height = v.videoHeight;
            trace.droppedFrames =
              v.getVideoPlaybackQuality().droppedVideoFrames;
          },
          { capture: true },
        );
      });
      await page.click("#play");
      await page.waitForFunction(
        () =>
          window.trace.elapsedMs || !document.querySelector("#error").hidden,
        null,
        { timeout: 80000 },
      );
      assert.equal(await page.locator("#error").innerText(), "");
      const run = {
        round: round + 1,
        mode,
        ...(await page.evaluate(() => window.trace)),
        segments: parts.size,
        bytes: [...parts.values()].reduce((a, b) => a + b, 0),
      };
      console.log(run);
      assert.equal(run.height, 720);
      assert.equal(run.segments, 12);
      assert.equal(run.bytes, report.runs[0]?.bytes ?? run.bytes);
      assert.ok(Math.abs(run.seconds - 24) < 0.15);
      assert.equal(
        await page.locator("#stalls").innerText(),
        String(run.stalls),
      );
      assert.equal(
        await page.locator("#runs td").first().innerText({ timeout: 3000 }),
        mode,
      );
      report.runs.push(run);
      writeFileSync(
        "dist/results.json",
        JSON.stringify(report, null, 2) + "\n",
      );
      await page.close();
    }
  }
  const median = (mode, key) => {
    const values = report.runs
      .filter((r) => r.mode === mode)
      .map((r) => r[key])
      .sort((a, b) => a - b);
    return (
      (values[Math.floor((rounds - 1) / 2)] + values[Math.floor(rounds / 2)]) /
      2
    );
  };
  const summary = modes.map((mode) => ({
    mode,
    ...Object.fromEntries(
      ["startupMs", "stalls", "waitMs", "elapsedMs"].map((k) => [
        k,
        median(mode, k),
      ]),
    ),
  }));
  console.table(summary);
  assert.ok(summary[0].waitMs > 4000, "Single should be bandwidth limited");
  assert.ok(
    summary[1].waitMs < summary[0].waitMs / 2,
    "Boost must at least halve median stall time",
  );
  assert.ok(
    summary[1].elapsedMs < summary[0].elapsedMs - 3000,
    "Do not hide stalls in startup",
  );
  assert.ok(
    summary[2].elapsedMs >= summary[0].elapsedMs - 1500,
    "Shared control cannot add capacity",
  );
} finally {
  server.kill();
  await browser?.close();
}
