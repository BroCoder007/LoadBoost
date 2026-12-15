// Regenerate the bundled 24 second animation with npm run clip (requires FFmpeg).
import { createCanvas } from "@napi-rs/canvas";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { writeFileSync } from "node:fs";
const W = 1280,
  H = 720,
  fps = 24;
const canvas = createCanvas(W, H),
  c = canvas.getContext("2d");
const { sin, cos, PI, pow, abs } = Math;
const ff = spawn(
  "ffmpeg",
  [
    "-y",
    "-loglevel",
    "error",
    "-f",
    "rawvideo",
    "-pixel_format",
    "rgba",
    "-video_size",
    "1280x720",
    "-framerate",
    "24",
    "-i",
    "-",
    "-f",
    "lavfi",
    "-i",
    "aevalsrc=0.018*(sin(2*PI*110*t)+sin(2*PI*165*t)+sin(2*PI*220*t)+sin(2*PI*277.18*t)*(0.5+0.5*sin(t)))*(1-cos(2*PI*t/6)):s=44100:d=24",
    "-c:a",
    "aac",
    "-b:a",
    "64k",
    "-c:v",
    "libx264",
    "-preset",
    "veryfast",
    "-pix_fmt",
    "yuv420p",
    "-g",
    "48",
    "-sc_threshold",
    "0",
    "-b:v",
    "1100k",
    "-maxrate",
    "1100k",
    "-minrate",
    "1100k",
    "-bufsize",
    "1100k",
    "-x264-params",
    "nal-hrd=cbr",
    "-f",
    "hls",
    "-hls_time",
    "2",
    "-hls_playlist_type",
    "vod",
    "demo/movie.m3u8",
  ],
  { stdio: ["pipe", "inherit", "inherit"] },
);
function rect(color, x, y, w, h) {
  c.fillStyle = color;
  c.fillRect(x, y, w, h);
}
function disk(color, x, y, r) {
  c.fillStyle = color;
  c.beginPath();
  c.arc(x, y, r, 0, PI * 2);
  c.fill();
}
function sky(y, h, colors) {
  const g = c.createLinearGradient(0, y, 0, y + h);
  colors.forEach((v, i) => g.addColorStop(i / (colors.length - 1), v));
  rect(g, 0, y, W, h);
}
function pine(x, y, h) {
  c.fillRect(x - h * 0.011, y - h, h * 0.022, h);
  for (let i = 0; i < 13; i++) {
    const b = y - h + i * h * 0.065,
      w = h * (0.026 + i * 0.011);
    c.beginPath();
    c.moveTo(x, b - h * 0.05);
    c.lineTo(x - w, b + h * 0.15);
    c.lineTo(x, b + h * 0.11);
    c.lineTo(x + w, b + h * 0.15);
    c.fill();
  }
}
function layer(j, color) {
  const off = createCanvas(1700, 720),
    brush = off.getContext("2d");
  c.clearRect(0, 0, W, H);
  const ridge = (x) =>
    438 +
    10 * j -
    (74 - 9 * j) * abs(sin(x * 0.005 + j * 2)) -
    pow(abs(x - 820) / 750, 1.65) * (95 + j * 29) +
    30 * sin(x * 0.011 + j * 5) +
    12 * sin(0.024 * x + j) +
    4 * cos(0.08 * x) +
    3 * sin(0.13 * x) +
    1.5 * sin(0.51 * x);
  brush.fillStyle = color;
  for (let x = 0; x < 1700; x++) {
    const y = ridge(x);
    brush.fillRect(x, y, 1, 460 - y);
    if (j >= 2 && rand() < 0.42)
      brush.fillRect(x - 1, y - rand() * j * 3, 2, 15);
  }
  return off;
}
let seed = 22;
function rand() {
  seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
  return seed / 4294967296;
}
const layers = ["#e68279", "#b05a71", "#713f65", "#45305a", "#282349"].map(
  (col, i) => layer(i, col),
);
const stars = Array.from({ length: 170 }, () => [
  rand() * W,
  rand() * 195,
  rand() * 1.45,
]);
const ripples = Array.from({ length: 1150 }, () => [
  rand() * W,
  rand(),
  rand() * PI * 2,
]);
const trees = Array.from({ length: 135 }, () => [
  rand() * 1710,
  45 + rand() ** 3 * 230,
]);
function frame(t) {
  sky(0, 460, ["#35295f", "#895184", "#f48275", "#ffb26b", "#ffda91"]);
  for (const [x, y, r] of stars)
    disk("#fff5e689", x, y, r * (0.8 + 0.2 * sin(t * 2 + x)));
  const sx = 860 - t * 2,
    sy = 258 + t * 1.6;
  const glow = c.createRadialGradient(sx, sy, 65, sx, sy, 340);
  glow.addColorStop(0, "#ffdf88ca");
  glow.addColorStop(1, "#ff955200");
  disk(glow, sx, sy, 340);
  disk("#fff5bd", sx, sy, 82);
  for (let i = 0; i < 24; i++)
    rect(
      "#ffbc9044",
      ((149 * i + t * (4 + (i % 4))) % 1650) - 330,
      135 + ((i * 57) % 210),
      90 + 110 * (1 + sin(i)),
      1 + (i % 3),
    );
  layers.forEach((l, j) => c.drawImage(l, -j * j * t * 0.59, 0));
  sky(460, 260, ["#eb8c79", "#87476a", "#231e43"]);
  for (const [x, z, p] of ripples) {
    const offset = sin(t * 2 + p),
      xx = x + offset * (2 + 12 * z),
      yy = 461 + z * z * 259;
    const bright =
      abs(xx - sx) < (60 + 100 * z) * (0.6 + 0.4 * sin(yy + t * 1.7));
    rect(
      bright ? "#ffe394ac" : p > 3 ? "#321e502f" : "#ffb77942",
      xx,
      yy,
      (1.2 + offset) * 20 * (z + 0.3),
      1 + z,
    );
  }
  for (let i = 0; i < 8; i++) {
    const x = 200 + t * 23 + 37 * i,
      y = 178 + 24 * sin(i * 7) + sin(t + i) * 8 - t;
    c.beginPath();
    c.strokeStyle = "#45264b";
    c.lineWidth = 2.6;
    const dy = sin(t * 4 + i) * 8;
    c.moveTo(x - 12, y + dy);
    c.quadraticCurveTo(x - 5, y - 3, x, y + 3);
    c.quadraticCurveTo(x + 5, y - 4, x + 12, y + dy);
    c.stroke();
  }
  c.fillStyle = "#121429";
  for (const [x, h] of trees) {
    const u = x - 17 * t;
    const y = 920 - 455 * pow(abs(u - 740) / 740, 2);
    if (y < 720 + h) {
      pine(u, y, h);
      c.fillRect(u - 24, y - 10, 48, 350);
    }
  }
}
for (let i = 0; i < fps * 24; i++) {
  frame(i / fps);
  if (!i) writeFileSync("web/poster.jpg", canvas.toBuffer("image/jpeg", 94));
  if (!ff.stdin.write(canvas.data())) await once(ff.stdin, "drain");
}
ff.stdin.end();
process.exitCode = (await once(ff, "exit"))[0];
