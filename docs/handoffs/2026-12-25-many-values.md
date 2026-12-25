# Handoff, 2026-12-25: a game with hundreds of values

## Attention
- The work is on the branch `scale-many-values`, not on `main`. Another project builds from the `main` checkout through `go.work`, so land it when its builds are idle.
- Nothing is pushed or released. The Linux and Windows checks have not run on these commits.
- After landing, restart a lab that is open. "Rebuild after a code change" alone keeps the old lab with the new library.

## Done
- Pointing tries curves and plain numbers first, so a few hundred values no longer push them past the time limit, and says when it ran out of time.
- A key read with several defaults shows a default that is on screen, keeps any number set once two defaults were read, and undo goes back to "left to the game".
- Names of close moments above the clip stack.
- `examples/stress`, a heavy made-up game to measure with. It is its own commit and can be dropped.

## Measured
About 400 values in `examples/stress`, one Mac, single runs unless said.

| What | Result |
|---|---|
| 4,000 value reads in one tick, in the lab | 61 µs, three runs |
| Page with 397 values | one refresh 3 ms, 2 late frames of 536 |
| Open a clip 1 min and 10 min into a run | 1.2 s, 7.2 s |
| `/api/at`, one spot | 23 to 29 s: about 10 s drawing, then up to 12 s of replays |
| One replay in `/api/at` | about 0.5 s, almost all in the 30 drawn frames |

To measure again, from the root:

    go run ./cmd/feel -hidden -addr 127.0.0.1:7931 -values /tmp/v.json -clips /tmp/c.json ./examples/stress

then press `more` and `next` a few times, `word`, keep the last 6 s, and ask `/api/at`.

## Remaining
- A value read only while painting a cached picture counts as not used in the clip. The game should read it where it draws the picture. The lab cannot tell from reads alone whether a cached picture is still on screen.
- Times and sizes past the 12 s limit of `/api/at` are not checked.
- Two plain numbers that cancel, such as `speed / weight` read in `Update`, are both missed by pointing. This is older than this branch.
- One tuned value holds for every place that reads the key. Tuning places apart needs a key per place.
- Ideas that need the owner's yes: a button or command that sets several keys at once, and a mark on a card whose default differs by place.
- A clip made from a moment ends 1.5 s after it, so a longer chain needs its end moved.
- Not tested: scrolling the column of items inside a clip, and Reduce Motion, which is a system setting.
- Proposed, not done: a `feel-clips.json` and a small probe script for `examples/stress`, so the timings can be measured again without clicking.
- Proposed, not done: a seeded test in `cmd/feel/log_test.go` that runs many histories and checks that going all the way back restores the start. A temporary one found the lost step in `b8f3572`.

## Next step
Land the branch on `main`, then ask the owner whether to release it.

## Decisions
| When | Decision | Why | Evidence | Result |
|---|---|---|---|---|
| 2026-12-25 | Do not group values in the drawing step of pointing | `Seconds` multiplies by `allMotion.time`, so nudging both nearly cancels | A two-value game returned nothing | Grouping was ten times faster and was removed |
| 2026-12-25 | Keep times one to a replay | Same cancellation | `TestPlainNumbersAreReplayedFirstAndTimesAlone` | Kept |
| 2026-12-25 | History records whether a value was in the file | A default learned later changes what a number means | `log_test.go` | Kept |
| 2026-12-25 | No change for slow reads or a slow page | Neither showed | Table above | None |

Gotchas: `go test` and the lab need a screen that is on (`caffeinate -u -t 5`). Test a search that splits groups against values that cancel, not only against a stand-in that assumes they never do.

## Finish condition
Each suspected problem measured, what failed fixed or written down, checks green. Met.

## Verify state
`go vet`, `go vet -tags ebitenginevmguest`, `go test ./...` and `go test -tags ebitenginevmguest .` pass on macOS (run on this branch's last commit).

## Worktree cleanup
The temporary worktree and builds were removed. The branch stays.

## New words people see
- In the answer to pointing: "It ran out of time before it could check N values that may matter only in movement."
- In the history: "<Name> back to the default".

## Report
https://claude.ai/artifact/1UyLmpuUu8dzbPQXKbHAZJ (private to the owner).

## To continue
> Work in the `feel` repository. Read `AGENTS.md` and `docs/handoffs/2026-12-25-many-values.md`. The branch `scale-many-values` holds reviewed fixes. Check with the owner that no build is using the checkout, fast-forward `main` to it, run the checks, and ask before any push or release.
