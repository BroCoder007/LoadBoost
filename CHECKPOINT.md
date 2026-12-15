# LoadBoost development log

Base commit 72d29bc. Review branches in order. Each branch includes the preceding work.

1. [Story #1](https://github.com/BroCoder007/LoadBoost/issues/1) · `codex/segment-engine` · HTTP transport, playlist validation and bounded, seek-aware prefetch. Run `go test ./...`. Windows uses both source binding and IP_UNICAST_IF. A public Mux test playlist and first video segment were retrieved over Ethernet. Wi-Fi became unavailable during initial testing.
2. [Story #2](https://github.com/BroCoder007/LoadBoost/issues/2) · `codex/player` · loopback player, original demo and live stats on top of [PR #4](https://github.com/BroCoder007/LoadBoost/pull/4). Edge played both the demo and the Mux stream at 720p and resumed after a seek to 120 seconds. Both workers delivered video on the system route.
3. [Story #3](https://github.com/BroCoder007/LoadBoost/issues/3) · `codex/playback-evidence` · [PR #6](https://github.com/BroCoder007/LoadBoost/pull/6) includes [PR #5](https://github.com/BroCoder007/LoadBoost/pull/5) and all preceding work. Browser benchmarks, shared-link control, GitHub Actions and the fix for a sleeping backup on a one-segment movie. See [measured results](docs/benchmark.md).

## Resume

The complete checkout is on `codex/playback-evidence`. Use `npm ci`, `npm test` and `npm run benchmark -- 3` to reproduce. Run `npm start` for the player. Review the three draft PRs in order, preserving commits and updating the next base branch to main after each merge. No PRs have been merged at this checkpoint.

The next field test needs two working independent internet connections. Run the same fixed-quality stream on each separately, then together, watching adapter counters and stalls. The initial machine had only one usable route during playback tests.

Keep the same player, quality, and lookahead for both modes. Measure startup separately from stalls. Do not infer physical link aggregation from a shaped demo.
