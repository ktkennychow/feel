# Handoff: point, try, tell (2026-12-23)

Everything is on the local branch `next`. Nothing was pushed, `main` and the tags did not move, and there are no new dependencies. For what was built and why, read [the research](../research/2026-12-23-next.md) first.

## Attention

1. **Click in the real game window.** The labs ran hidden all night, so no real mouse or key ever reached the window. The same code ran through the `point` command. This is the first thing to try.
2. **Judge the feel.** Nobody has heard or felt anything. Try a curve, flip two versions while the clip loops, and hold a knob for a while.
3. **The one task that still fails:** making only one button darker, when its color is shared. The page finds the value but does not say who else uses it.
4. **`git diff main..next` is large**, about 3,300 new lines. Read `versions.go`, `log.go`, `scout.go` and `point.go`, in that order.

## Done

- **Point.** Click something in the game window: the clip pauses and the page shows the values behind that spot. Resting on a knob lights up what it changes.
- **Try.** Versions A to Z are changes on top of your values. Flip with the keys 1, 0 and A to Z, at the same tick. Take or drop them. "Hide names" compares without knowing which is which.
- **Tell.** Every change has a name on it. Cmd+Z takes back your own last step. History goes back to any of the last steps. "Copy changes" gives lines a coworker can read.
- **For agents.** `try`, `/api/wait`, `/api/at`, and film strips of several versions. All of it runs in a second copy of the game that nobody sees.
- **Protection.** Others get an error (409) when they would change your value, or remove your version, clip or note, or the version on your screen.
- **Two old bugs.** A number pulled into range shows as it really is, and a paused clip shows every change.

## Remaining

| What | Why it was left |
|---|---|
| Say who else uses a value, before you turn it | Needs a search over other clips. The most useful next step. |
| A darker and lighter control for colors | The browser's own color window is awkward. The ring beside it is only how solid the color is. |
| "Hide names" for one group of values | Versions that also differ elsewhere give themselves away. |
| Clicking the middle of a shape does not find its corners | The search looks at the spot, and corners change nothing there. |
| How long a movement takes, as a number | Both testers asked. The lab does not know what moves. |
| The first strip after the start may differ in one pixel by 1 of 255 | Seen in the example on desktop, twice in two starts. All later ones are the same. Cause not found. |
| A note number may be used again after a restart | Only when the newest note was removed before it. |

## Next step

Try it for ten minutes with a real clip, then choose from the list below.

## For the owner to choose

1. **Merge and release?** Recommended after your ten minutes: merge into `main`, release as v0.2.0. `undo`, `set` and `unnote` changed for scripts, see the changelog.
2. **`feel.versions.json` in git or not?** It holds the versions you have not taken yet. Recommended: ignore it in the game, unless you want to share offers.
3. **"Copy changes" gives readable lines, no longer JSON.** The JSON is still at the bottom of the page. Recommended: keep.
4. **Large rounding in the real game is slow in the game itself.** Boxes at 8 and tiles at 20 made 278 of 359 pictures late, in the old lab too. At 0 it was none of 542. Players would feel it, so check it there.

**Answered by the owner on 2026-12-23, after the night:** yes to 1, 2 and 3. `main` now holds `next`. v0.1.0 never had a tag, so v0.2.0 is the first one. Push `main`, wait until the checks pass on Mac, Windows and Linux, and only then tag.

## Decisions

| When | Decision | Why | Evidence | Result |
|---|---|---|---|---|
| about 03:30 | Point, try, tell, not a nicer panel or an MCP server | The person and the agent failed for the same three causes | Both first tests | Marks and calls better |
| step A | A version is a set of changes, not a copy | Flipping compares one idea | First person test | Comparing 4 → 8 |
| step B | Search by changing each value and looking at the picture | Nothing to add to a game | A trial on the real game: no noise | About 4 s when paused |
| step B | A second, unseen copy of the game for agents | They must not move your picture | 13 changes of the screen before | None unasked |
| after the first repeat | Replay all clips unseen at the start | Agents got errors for values not read yet | 7 failed calls | 0 |
| after the first repeat | Hidden names include the last commit and skip look-alikes | The tester compared two equal versions | Task 5 took 27 steps | 9 |
| after the review | Committed values are protected too | They are tuned by hand | Reviewer changed one without an error | An agent alone in its own lab must also send `from` |
| after the review | Everyone who worked on a version counts, not only the last | A second edit removed the protection | Second reviewer proved it | Tests seen red, then green |

**Gotchas:** a lab cannot start while the screen sleeps. Open only one lab on the same files. A game that draws with real time or its own random numbers cannot be searched, and the lab says so.

## Finish condition

| Asked for | Met? |
|---|---|
| Research with links | Yes |
| Both tests again, with numbers | Yes. Better, but one task still fails and the agent reacts later. |
| README checks, same replay on desktop and phone, five minutes without lag | Yes, except the one pixel above |
| Page in light and dark, wide and narrow, with real pointer and keys | Yes, in Chromium only |
| Docs describe what exists | Yes |
| This handoff | Yes |

## Verify state

- `go vet ./...`, `go vet -tags ebitenginevmguest .`, `go test -race ./...` pass (verified: ran on the last code change).
- The real game gives the same 12 pictures twice, on desktop and phone (verified: `/api/strip.png` with `size=0` and `size=1`, compared by checksum).
- Five quiet minutes on the final build with the real game: 10 of 18,018 pictures late, worst 32 ms, memory flat at 194 to 199 MB (verified: `pace` in the state, and `ps`). The old lab needed 140 to 148 MB.
- The report page with a picture is private to the owner. Its link is in the summary of the session, because this repository is public.
- One full review and one light one. All proven findings are fixed. The fixes after the light review had tests but no third reviewer.

**Not checked:** the real game window with a mouse, sound, Safari and Firefox, the mouse wheel, the system's color window, `rebuild` while versions exist, `restore` on the real game, Windows and Linux, and GitHub's checks.

## Cleanup

No worktree was made. All labs, test servers and browsers that this run started are stopped. The real game's repository was only read. Its values and clips were used as copies.

## New text on screen

"+ New version", "Yours", "Last commit", "Take", "Drop", "Hide names", "Keep this one", "At this spot", "Used so far", "Not used here", "Copy N changes", "History", "Go back to here", "Version A is back.", "Left as it is, because it was changed since: …". Errors for others: "version A holds work of the person. Make your own with "try".", "version A is on the screen of the person now. Try again later.", "the person made this clip.", "the person wrote this note. Answer it instead."

## Ideas for the shared rules (nothing was changed)

- A first person test before the design paid for itself. So did repeating it, because the first repeat found a mistake in the design.
- Say in a review brief: try to destroy the other person's work. That found the two worst bugs.

## To go on

```text
Work in the `feel` repository on the branch `next`. Read AGENTS.md, then
docs/handoffs/2026-12-23-point-try-tell.md and docs/research/2026-12-23-next.md.
Goal: before the person turns a value, the page says what else uses it, so that
"make only this button darker" cannot surprise them. Use the clips the lab
already knows, and add nothing to the games. Done means: a fresh tester with
only a mouse and a keyboard notices the shared color before changing it, the
search gets no slower on the open clip, and the checks in AGENTS.md pass.
```
