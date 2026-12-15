"use strict";
const $ = (id) => document.getElementById(id);
const text = (id, value) => ($(id).textContent = value);
const show = (id, visible) => ($(id).hidden = !visible);
const choice = (name) =>
  document.querySelector("input[name=" + name + "]:checked").value;
const demo = () => choice("source") === "demo";
const boost = () => choice("mode") === "boost";
const shared = () => demo() && boost() && $("shared").checked;
const results = new Map();
const video = $("video");
const now = () => performance.now();
const sec = (ms) => (ms / 1000).toFixed(1) + " s";
const canvas = document.querySelector("canvas");
const pen = canvas.getContext("2d");
let current,
  adapters = [],
  metrics,
  historyData;

function reset() {
  metrics = {
    started: null,
    startup: null,
    stalls: 0,
    waiting: 0,
    since: null,
    seeking: false,
  };
  historyData = [[], []];
  text("buffer", "0.0 s");
  text("startup", "—");
  text("stalls", "0");
  text("waiting", "0.0 s");
  show("traffic", false);
  chart([0, 0]);
}
function chart(rates) {
  pen.clearRect(0, 0, 560, 116);
  pen.lineWidth = 2;
  pen.strokeStyle = "#34333e";
  for (const y of [18, 60, 102]) {
    pen.beginPath();
    pen.moveTo(0, y);
    pen.lineTo(560, y);
    pen.stroke();
  }
  const peak = Math.max(1, ...historyData.flat());
  rates.forEach((rate, i) => {
    text(
      i ? "rateB" : "rateA",
      (i ? "B" : "A") + " · " + rate.toFixed(1) + " Mbps",
    );
    const line = historyData[i];
    line.push(rate);
    if (line.length > 60) line.shift();
    if (i && !boost()) return;
    pen.strokeStyle = i ? "#ffac77" : "#bda6ff";
    pen.lineWidth = 4;
    pen.beginPath();
    line.forEach((v, k) =>
      pen.lineTo(
        ((60 - line.length + k) * 560) / 59,
        103 - i * 5 - (90 * v) / peak,
      ),
    );
    pen.stroke();
  });
}

function options() {
  const ips = [$("primary").value];
  if (boost() && $("secondary").value) ips.push($("secondary").value);
  return {
    demo: demo(),
    boost: boost(),
    shared: shared(),
    ips,
    url: $("quality").value || $("url").value.trim(),
  };
}
function refresh() {
  if (current) return;
  reset();
  show("error", false);
  show("lanes", demo());
  show("sharedLabel", boost());
  show("compare", false);
  show("results", demo() && results.size > 0);
  show("external", !demo());
  show("routes", !demo());
  for (const id of ["laneB", "extra", "second"]) show(id, boost());
  video.poster = demo() ? "/poster.jpg" : "";
  text("title", demo() ? "Afterglow" : "Your stream");
  text(
    "subtitle",
    demo() ? "Demo clip  /  720p  /  24 seconds" : "HLS  /  Video on demand",
  );
  text("sample", demo() ? "Demo · simulated links" : "Segment traffic");
  text("play", boost() ? "Play with Boost" : "Play with Single");
  text("status", "Ready");
  text(
    "hint",
    shared()
      ? "Simulated shared link. Both transfers compete for the same 0.8 Mbps, below the clip’s 1.21 Mbps."
      : demo()
        ? "Simulated links. The clip needs 1.21 Mbps. Try both modes and compare time stalled."
        : !boost()
          ? "One connection fetches segments in order."
          : $("secondary").value
            ? "Both networks will transfer video. Mobile data charges may apply."
            : "Two connections share this network. Choose a separate adapter for more bandwidth.",
  );
  show("overlay", true);
}
function updateSecondary() {
  const main = $("primary").value;
  $("secondary").replaceChildren(new Option("Same network", ""));
  if (main)
    for (const a of adapters)
      if (a.ip && a.ip !== main)
        $("secondary").add(new Option(a.name + " · " + a.ip, a.ip));
}
async function networks() {
  adapters = await (await fetch("/adapters")).json();
  for (const a of adapters)
    $("primary").add(new Option(a.name + (a.ip ? " · " + a.ip : ""), a.ip));
  updateSecondary();
}
function error(message) {
  text("error", message);
  show("error", true);
}
async function startRequest(o, signal) {
  const res = await fetch("/open", {
    method: "POST",
    body: JSON.stringify(o),
    signal,
  });
  if (!res.ok) throw Error(await res.text());
  return res.json();
}
function stopWait() {
  if (metrics.since !== null) {
    metrics.waiting += now() - metrics.since;
    metrics.since = null;
  }
  text("waiting", sec(metrics.waiting));
  show("busy", false);
}
function tick() {
  const ranges = video.buffered;
  let ahead = 0;
  for (let i = 0; i < ranges.length; i++) {
    if (
      ranges.start(i) <= video.currentTime + 0.1 &&
      ranges.end(i) > video.currentTime
    )
      ahead = ranges.end(i) - video.currentTime;
  }
  text("buffer", ahead.toFixed(1) + " s");
  text(
    "waiting",
    sec(metrics.waiting + (metrics.since === null ? 0 : now() - metrics.since)),
  );
}
async function sample(run) {
  if (run.sampling) return;
  run.sampling = true;
  try {
    const res = await fetch(run.base + "stats", {
      signal: run.controller.signal,
    });
    if (current !== run) return;
    if (!res.ok)
      throw Error("Session closed. Only one player can run at a time.");
    const stats = await res.json();
    if (current !== run) return;
    const stamp = now();
    const rates = stats.map(
      (p, i) => ((p.bytes - run.bytes[i]) * 8) / (stamp - run.last) / 1000,
    );
    chart([rates[0], rates[1] || 0]);
    run.last = stamp;
    run.bytes = stats.map((p) => p.bytes);
    show("traffic", true);
    text(
      "traffic",
      stats
        .map((p, i) =>
          [
            (i ? "B" : "A") + " · " + run.names[i],
            (p.bytes / 1e6).toFixed(2) + " MB",
            p.delivered + " delivered",
            p.active ? "Fetching segment " + p.active : "Idle",
            p.failures ? p.failures + " failed requests" : "",
          ]
            .filter(Boolean)
            .join("    /    "),
        )
        .join("\n"),
    );
  } catch (e) {
    if (current === run) finish(e.message);
  } finally {
    run.sampling = false;
  }
}

function record() {
  if (!demo() || metrics.interrupted || metrics.started === null) return;
  const key = shared() ? "Shared" : boost() ? "Boost" : "Single";
  results.set(key, { ...metrics, elapsed: now() - metrics.started });
  $("runs").replaceChildren();
  for (const mode of ["Single", "Boost", "Shared"]) {
    const r = results.get(mode);
    if (!r) continue;
    const row = $("runs").insertRow();
    for (const value of [
      mode,
      sec(r.startup),
      r.stalls,
      sec(r.waiting),
      sec(r.elapsed),
    ])
      row.insertCell().textContent = value;
  }
  const other = key === "Single" ? "Boost" : "Single";
  const comparison =
    key === "Single" && results.has("Boost")
      ? "Boost"
      : key === "Single"
        ? "Shared"
        : key;
  const diff =
    results.get("Single")?.elapsed - results.get(comparison)?.elapsed;
  text(
    "verdict",
    Number.isFinite(diff)
      ? comparison +
          " took " +
          sec(Math.abs(diff)) +
          (diff >= 0 ? " less" : " more") +
          " than Single, including startup. Simulated links, same 720p clip."
      : "Play " + other + " for a comparison at the same quality.",
  );
  text("compare", "Compare with " + other);
  show("results", true);
  show("compare", true);
}
function finish(problem = "", ended = false) {
  const run = current;
  if (!run) return;
  current = null;
  clearInterval(run.timer);
  clearInterval(run.poll);
  run.controller.abort();
  stopWait();
  if (ended) record();
  run.player?.destroy();
  video.pause();
  video.removeAttribute("src");
  video.load();
  video.controls = false;
  video.poster = demo() ? "/poster.jpg" : "";
  if (run.base) navigator.sendBeacon(run.base + "stop", "");
  $("settings").disabled = false;
  $("play").classList.remove("stop");
  text("status", problem ? "Stopped" : ended ? "Finished" : "Ready");
  text("play", boost() ? "Play with Boost" : "Play with Single");
  show("overlay", true);
  if (problem) error(problem);
}
function clearQuality() {
  $("quality").replaceChildren();
  show("qualities", false);
}
async function play(inspect = false) {
  if (current) {
    finish();
    return;
  }
  if (!demo() && !$("url").value.trim())
    return error("Paste a direct .m3u8 playlist URL first.");
  if (!window.Hls?.isSupported())
    return error("Use a current browser with H.264 and Media Source support.");
  reset();
  show("error", false);
  const o = options();
  show("compare", false);
  const run = (current = {
    controller: new AbortController(),
    bytes: [0, 0],
    last: now(),
    names: demo()
      ? ["Simulated", "Simulated"]
      : [0, 1].map(
          (i) =>
            adapters.find((a) => a.ip === (o.ips[i] || o.ips[0]))?.name ||
            "Default",
        ),
  });
  const signal = run.controller.signal;
  $("settings").disabled = true;
  $("play").classList.add("stop");
  text("play", "Stop");
  text("status", "Connecting");
  show("overlay", false);
  show("busy", true);
  metrics.started = now();
  try {
    let result = await startRequest(o, signal);
    if (current !== run) return;
    if (result.variants) {
      clearQuality();
      for (const v of result.variants)
        $("quality").add(new Option(v.label, v.url));
      const hd = result.variants.find((v) => v.label.includes("x720 "));
      if (hd) $("quality").value = hd.url;
      show("qualities", true);
      finish();
      text("status", "Select quality");
      return;
    }
    run.base = "/s/" + result.id + "/";
    if (inspect) {
      finish();
      text("status", "Playlist ready");
      return;
    }
    if (!demo()) {
      text("title", new URL(o.url).hostname);
      text(
        "subtitle",
        $("quality").selectedOptions[0]?.text || "Fixed quality",
      );
    }
    const player = (run.player = new Hls({
      maxBufferLength: 24,
      maxMaxBufferLength: 32,
      backBufferLength: 25,
      fragLoadPolicy: {
        default: {
          maxTimeToFirstByteMs: 85000,
          maxLoadTimeMs: 90000,
          timeoutRetry: null,
          errorRetry: null,
        },
      },
    }));
    run.timer = setInterval(tick, 150);
    run.poll = setInterval(() => sample(run), 500);
    player.on(Hls.Events.ERROR, (_, data) => {
      if (current === run && data.fatal)
        finish(
          "Playback failed (" +
            data.details +
            "). Check the stream, codec and networks.",
        );
    });
    player.on(Hls.Events.MANIFEST_PARSED, () => {
      video.controls = true;
      video.play().catch((e) => {
        if (current !== run) return;
        if (e.name === "NotAllowedError") {
          show("busy", false);
          text("status", "Press play");
          metrics.started = null;
        } else if (e.name !== "AbortError") finish(e.message);
      });
    });
    player.loadSource(run.base + "movie.m3u8");
    player.attachMedia(video);
  } catch (e) {
    if (current === run) finish(e.message);
  }
}
video.onplay = () => {
  if (current && metrics.started === null) metrics.started = now();
};
video.onplaying = () => {
  if (!current) return;
  if (metrics.startup === null) {
    metrics.startup = now() - metrics.started;
    text("startup", sec(metrics.startup));
  }
  metrics.seeking = false;
  stopWait();
  text("status", "Playing");
};
video.onwaiting = () => {
  if (
    !current ||
    video.paused ||
    video.seeking ||
    metrics.seeking ||
    video.ended ||
    metrics.startup === null ||
    metrics.since !== null
  )
    return;
  metrics.since = now();
  text("stalls", ++metrics.stalls);
  text("status", "Buffering");
  show("busy", true);
};
video.onpause = () => {
  if (current) {
    if (!video.ended) metrics.interrupted = true;
    stopWait();
    text("status", "Paused");
  }
};
video.onseeking = () => {
  if (current) {
    if (metrics.startup !== null) metrics.interrupted = true;
    metrics.seeking = true;
    stopWait();
    text("status", "Seeking");
  }
};
video.onseeked = () => {
  if (current && video.paused) text("status", "Paused");
};
video.onended = () => {
  tick();
  finish("", true);
};
$("url").oninput = () => {
  clearQuality();
  refresh();
};
$("url").onkeydown = (e) => {
  if (e.key === "Enter") $("load").click();
};
$("primary").onchange = () => {
  updateSecondary();
  clearQuality();
};
$("settings").onchange = refresh;
$("play").onclick = $("overlay").onclick = () => play();
$("compare").onclick = () => {
  $("shared").checked = false;
  document.querySelector(
    "[name=mode][value=" + (boost() ? "single" : "boost") + "]",
  ).checked = true;
  refresh();
  play();
};
video.onratechange = () => {
  if (current && video.playbackRate !== 1) metrics.interrupted = true;
};
$("load").onclick = () => {
  clearQuality();
  play(true);
};
$("help").onclick = () => document.querySelector("dialog").showModal();
$("close").onclick = () => document.querySelector("dialog").close();
window.onpagehide = () => finish();
refresh();
networks().catch(() => error("Could not list adapters. Reload the player."));
