# Playback benchmark · 15 December 2026

The question is whether the viewer spends less time waiting at a fixed picture quality, including startup. This is a controlled test with real browser playback and simulated link capacities.

## Reproduce

Install Go 1.26+, Node 22+ and Microsoft Edge on Windows. From the repo root run:

```sh
npm ci
npm run benchmark -- 3
```

The console prints each run and the medians. Compare `dist/results.json` to [the original readings](edge-windows.json). For a quick visual check, open the executable, play the demo without touching the timeline, then click **Compare with Single**. The table at the bottom tracks the latest uninterrupted run of each mode in the current page.

## What was held constant

- The same original 1280×720 H.264/AAC clip, split into twelve two-second TS segments. The browser received 3,624,452 media bytes in every run. The nominal duration is 24 seconds, with roughly 0.09 additional seconds on the browser timeline.
- The same local HTTP server, hls.js version, fixed rendition, six-segment queue and prefetch policy. Even Single can prefetch while the movie plays. Only the worker count and bandwidth sharing change.
- Playwright drives a fresh Edge page per trial. Order rotates from Single → Boost → Shared, to Boost → Shared → Single, to Shared → Single → Boost.
- The demo source paces the encoded bytes in memory in chunks of up to 10,000 bytes. Each limiter allows 100,000 bytes per second. Single has one worker. Boost has two workers with separate limits. Shared has two workers using the same limiter. No Wi-Fi or cellular network is involved in this benchmark.

The browser reports the time from the play click to the first `playing` event, the number and duration of later `waiting` to `playing` intervals, and elapsed time from click through `ended`. Startup is excluded from stalls. Dropped frames are recorded separately. All runs use muted playback at normal speed without pauses or seeks. The test also checks that the on-screen stall count agrees with the independent event listener.

## Results

Medians of three runs per mode on Windows with Edge 159.0.4402.55

| Mode | Startup | Stalls | Time stalled | Click to end |
| --- | ---: | ---: | ---: | ---: |
| Single, 0.8 Mbps | 3.119 s | 6 | 13.530 s | 40.735 s |
| Boost, 2 × 0.8 Mbps | 3.110 s | 0 | 0.000 s | 27.292 s |
| Shared, 0.8 Mbps total | 5.899 s | 5 | 10.893 s | 40.866 s |

Every Boost trial finished without a stall. The difference between median start-to-finish times was **13.443 seconds** (33% shorter) with independent capacity. With the same total capacity the two-worker run finished 0.131 seconds later than Single.

A single path cannot sustain a 1.21 Mbps clip at 0.8 Mbps. Two independent limits offer 1.6 Mbps together. With one shared limit, concurrent downloads delayed the first segment. Counting only rebuffering would miss the longer startup.

## What this establishes

The player can use extra throughput to reduce waiting when another path adds capacity. The queue and browser really run, but these limits do not model fluctuating wireless service, packet loss, routing, server throttling or metered costs. This compares LoadBoost modes, not competing players or commercial services. It does not predict the effect of adding an adapter on a particular computer.

For a separate functional check, Edge played the [Mux public stream](https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8) at 720p over the system route. Both workers received real video and playback continued after seeking to 120 seconds. An Ethernet-bound request also retrieved the first 5,312,128-byte segment of the highest rendition. Wi-Fi became unavailable before a two-adapter trial. See [the field test instructions](../README.md#measure-the-difference).

The recorded benchmark binary was built before the one-segment wakeup fix in a4a0e0d. The twelve-segment demo already had work for the second worker. A separate playback check after that fix used the in-page comparison in one Edge tab, with 40.6 seconds for Single and 27.4 seconds for Boost.
