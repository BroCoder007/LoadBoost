# LoadBoost
LoadBoost is a local HLS movie player. It starts a second transfer while the first is busy, so later video segments can arrive before you need them. It runs on your computer and opens a local page in your browser.

![LoadBoost showing the Afterglow demo, connection settings and playback monitor](docs/player.png)

## Run

Use Go 1.26+, Node.js 22+ with npm and a browser with Media Source Extensions and H.264/AAC support. Tested on Windows with Microsoft Edge.

```sh
npm ci
npm test
npm start
```

Keep the terminal open. Press Ctrl+C to stop the server. Use `npm run build` to create a standalone Windows executable at `dist/LoadBoost.exe`. Launch it directly on Windows. It embeds the player and demo and needs no Node, Go or FFmpeg at runtime. Use `-open=false` to skip opening the browser. On other systems build with `go build -o loadboost .` after `npm ci`.

## Watch

1. Play **Afterglow**, the 24-second offline demo. Let it finish, then click **Compare with Single**. The comparison below the player shows startup, stalls and elapsed time. To model a single bottleneck, choose **Boost** and check **Share one 0.8 Mbps limit**. Pausing, seeking or changing speed excludes that run from the table.
2. For a real movie, select **Stream URL**, paste a direct public `.m3u8` link, and click **Load**. Try the [Mux test playlist](https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8). Pick a fixed quality if the playlist offers multiple renditions.
3. Choose **Boost**. Pick a specific primary adapter to see other available adapters under **Second connection**. Use independent internet connections such as wired broadband and a USB phone tether. The default uses two connections on the same route. Both can transfer video, including metered data. Some providers reject requests from different IPs.
4. Watch the buffer, stalls and per-path traffic. Stop before switching modes. Compare at the same quality. If both paths share a bottleneck or the first already keeps up, an extra connection may provide no benefit and can increase overhead.

## Measure the difference

In [nine controlled Edge playbacks](docs/benchmark.md), the 720p demo took a median of **40.7 seconds** on one simulated 0.8 Mbps link and **27.3 seconds** with two independent 0.8 Mbps links. Stalls fell from six to zero. Two workers sharing the original limit took **40.9 seconds**. Real performance depends on the available connections and source.

Run `npm run benchmark` for one pass or `npm run benchmark -- 3` for three rounds in rotating order. This builds the executable, launches a headless browser and writes raw readings to `dist/results.json`. It uses installed Microsoft Edge on Windows and Chrome elsewhere. Set `BROWSER_CHANNEL` to override the browser. See [the measurements and method](docs/benchmark.md).

To check your own networks, choose a quality whose bitrate is above your primary connection's sustained speed and below the combined rate. Play the same uninterrupted section with Single, then Boost, then reverse the order. Verify both adapters are carrying bytes in your OS. Compare time stalled **and** startup. Identical results on a fast network are normal.

## Scope

- One active movie per process, public IPv4 HTTP(S) sources, completed unencrypted HLS with individual TS or single-map fragmented MP4 segments and audio in the same stream. No login, DRM, live, separate audio tracks, byte ranges, or browser-wide acceleration. No quality switching during a run. If combined bandwidth falls short, select a lower rendition.
- Each worker requests one segment at a time. A six-segment window starts at the browser's request. The primary starts the first segment. Idle workers take the earliest free work. A second worker may retry a demanded segment after three seconds, and the first successful result wins. Seeking drops obsolete work. Browser buffering is additional. Limits are 2 MiB per playlist and 24 MiB per segment. Extra transfers and retries can consume data you never watch.
- The server listens on 127.0.0.1. It retains media in memory and serves locally packaged hls.js. Source requests go directly to the selected origin and may follow redirects. Use only trusted streams. The demo makes no external media requests. Closing the page requests cleanup, with a three-minute idle timeout if the page disappears.
- Windows uses IP_UNICAST_IF and an explicit source address. Elsewhere the OS routes traffic from the selected source IP. Check actual network counters before assuming independent links. Refresh the page after network changes.

## Development

Run `go test ./...` and `go vet ./...` after installing dependencies. Set `LOADBOOST_TEST_URL` to a public playlist and optionally `LOADBOOST_TEST_INTERFACE` to an adapter name to opt into `go test -run TestPublicSource -count=1 -v`. This downloads the first segment at the highest listed bandwidth. Rebuild the original animation with `npm run clip` and FFmpeg with libx264, then rebuild the player.

See the [development log](CHECKPOINT.md) for the user stories and branch order. Project license in [LICENSE](LICENSE). The browser loads [hls.js](https://github.com/video-dev/hls.js) under its [own license](web/hls-license.txt). The Go server uses [gohlslib](https://github.com/bluenviron/gohlslib) for playlist parsing.
