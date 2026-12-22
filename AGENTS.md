# Notes for coding agents

Read the part that fits your task:

- [Use the lab on a game](#use-the-lab-on-a-game)
- [Change this repository](#change-this-repository)

## Use the lab on a game

The [README](README.md) says how a game uses the library.

### Start it

Run this in the game's module. It keeps running, so put it in the background.

```sh
go tool feel -hidden -addr 127.0.0.1:7931 -values /tmp/try.json -clips /tmp/try-clips.json ./cmd/mygame
```

- `-hidden`: no window, page or sound. A screen must still be on while the lab starts. On a Mac, `caffeinate -u -t 5` wakes it. Once the lab runs, the screen may sleep.
- `-addr`: use your own port. The person's lab may be open on the default, 7788. Send requests to exactly this address. `localhost` is refused.
- `-values` and `-clips`: the lab writes to these files. When you only want to look or try, give it copies of your own. Without the flags it uses `feel.json` and `feel-clips.json` in the current folder. A game may keep its `feel.json` elsewhere: find the file it embeds. A missing file means the defaults in the code.

Stop it with Ctrl-C or `kill`.

### Values belong to the person

The values in the game's `feel.json` are tuned by hand. Never change or commit them unless the person asks.

### Commands

Send one JSON command to `POST /api/do` with the header `X-Feel: 1`. The answer comes when you can see the effect, so you do not need to sleep. Add `"now":true` to get the answer as soon as the command is accepted.

Success is 200 with `{"cur":0,"pos":30,"message":""}`: the open clip (-1 while the game is open to play), the tick and any message. An error is plain text. 400 means the command is wrong. 500 means the game stopped or the build failed. 504 means it was not done after 60 seconds.

A tick is one update of the game. `tps` in the state says how many there are in a second. "Play" below means the game is open to play and not looping a clip.

| `op` | Fields | What it does | Answers when |
|---|---|---|---|
| `play` | | Starts a new game to play. | the game is ready |
| `open` | `n`: clip number, from 0 | Opens a clip and loops it. | the clip is ready |
| `size` | `n`: number in `sizes` | Changes the screen and starts again. | it is ready again |
| `rebuild` | | Builds the game again after a code change. | the build ended and it is ready |
| `press` | `text`: element id | In play only. Presses an element from `elements`. | the press is released |
| `keep` | `n`: seconds | In play only. Makes a clip of the last `n` seconds and opens it. | the clip is ready |
| `moment` | `n`: number in `moments` | In play only. Makes a clip of that moment and opens it. | the clip is ready |
| `set` | `key`, `value`: array | Changes a value the game has read. A number is `[12]`, a curve `[x1,y1,x2,y2]`, a color `[r,g,b,a]` from 0 to 255. Out of range numbers are pulled into range. | it is drawn |
| `undo` | `key` | Puts one value back to the last commit. | it is drawn |
| `undoAll` | | Puts all values back to the last commit. | it is drawn |
| `before` | `on` | `true` shows the values of the last commit, `false` yours. | it is drawn |
| `run` | `on` | Plays or pauses the clip. | at once |
| `speed` | `n`: 0.05 to 2 | Sets the speed of the clip. 1 is normal. | at once |
| `seek` | `n`: tick in the clip | Clip only. Pauses at that tick. | it is drawn |
| `start` | `n`: ticks to move, + or - | Clip only. Moves the start of the clip. | the clip is ready |
| `end` | `n`: ticks to move, + or - | Clip only. Moves the end of the clip. | at once |
| `rename` | `text` | Clip only. Renames the clip. | at once |
| `delete` | | Clip only. Deletes the clip and starts a new game. | the game is ready |
| `note` | `text` | Clip only. Adds a note at the current tick. | at once |
| `unnote` | `n`: number in `notes` | Clip only. Removes a note. | at once |

`undo` is not "undo my last step". It goes back to the last commit, so it also drops changes the person has not committed. When the values file is not in git, it goes back to the values the lab started with.

### Pictures

- `GET /api/frame.png`: the picture on screen now.
- `GET /api/strip.png?n=8&from=0&to=60`: a film strip of the open clip. It is one PNG with `n` pictures (2 to 24, default 8), evenly spaced from tick `from` to tick `to` (default: the whole clip). Read it left to right, then top to bottom. Each picture shows its time. The clip stays where it was.

### State

`GET /api/state` returns JSON. The useful fields:

| Field | Holds |
|---|---|
| `knobs` | One entry for each value: `key`, `kind` (number, color or curve), `unit`, `value`, `before`, `def`, `limits`, `where` (file and line), `part` (how much of the clip uses it, from 0 to 1) |
| `clips`, `cur` | Clip names, and the open one (-1 in play) |
| `pos`, `len` | The tick on screen, and the length of the open clip |
| `marks`, `notes` | Presses and named moments in the clip, and its notes |
| `elements`, `moments` | In play: what can be pressed, and what happened so far |
| `sizes`, `size` | The screens, and the one in use |
| `ready`, `message`, `missing` | Whether a game is running, what went wrong, and an element id a press could not find |
| `linked` | `false` when the game does not use the library, so there is nothing to tune |
| `share` | `changes` since the last commit and all `notes`, ready to report |

### Example

This tries a value on copies of the person's files. Run it in the game's module.

```sh
cp feel.json /tmp/try.json
cp feel-clips.json /tmp/try-clips.json
go tool feel -hidden -addr 127.0.0.1:7931 -values /tmp/try.json -clips /tmp/try-clips.json ./cmd/mygame &
lab=$!
url=http://127.0.0.1:7931
until curl -sf $url/api/state >/dev/null; do sleep 1; done   # the first build takes a while
send() { curl -sS -H 'X-Feel: 1' -d "$1" $url/api/do; echo; }

send '{"op":"open","n":0}'
send '{"op":"set","key":"tile.radius","value":[12]}'
curl -sS -o /tmp/strip.png "$url/api/strip.png?n=8"
send '{"op":"undo","key":"tile.radius"}'
kill $lab
```

With no clips yet, make one: `play`, then `press` some ids from `elements`, then `keep`.

### What you cannot judge

The pictures show layout, color and where things are at each time. They do not let you hear the sound or feel the motion. You cannot tell whether something feels good. Say what you changed and what you saw, and let the person decide.

## Change this repository

Check every change:

```sh
go vet ./... && go vet -tags ebitenginevmguest . && go test ./...
```

| Folder | Holds |
|---|---|
| `.` | The library that games import. `link.go` is only in a game the lab runs. |
| `cmd/feel` | The lab: the program, its HTTP server and the page. |
| `examples/door` | A tiny game to try the lab on, with a clip. Its first comment has the command. |
| `internal/values` | Reading and writing `feel.json`. |
| `internal/wire` | The messages between a game and the lab. |

- Keep every game's name out. What only one game needs belongs in that game.
- Ask before you add a dependency.
- Keys, file formats and wire messages are read by other people's files and by older games. Do not break them.
- Comments say why, not how.
- Write plain American English.
- No `Co-Authored-By` lines in commits.

### Release

Versions are `vMAJOR.MINOR.PATCH`, with `-alpha.N` or `-rc.N` before a big release. No version number is in the code. A branch named after a minor version, such as `0.1`, is made only when an older version needs a fix and `main` has moved on.

1. In [CHANGELOG.md](CHANGELOG.md), move the notes under `## Unreleased` to `## vX.Y.Z` with today's date. Update the version in the README's install command.
2. Run the check above.
3. Commit.
4. Make a lightweight tag, with no message: `git tag vX.Y.Z`
5. Ask the owner. Only after a yes: `git push origin main vX.Y.Z`
6. Make one GitHub release for the tag. Its text is only the link `https://github.com/ktkennychow/feel/blob/vX.Y.Z/CHANGELOG.md`.

Never move or reuse a pushed tag. Go's module proxy and checksum database remember the first one forever, so a changed tag gives people the old code or a security error. Release a new patch instead.
