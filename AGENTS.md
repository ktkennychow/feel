# Notes for coding agents

Read the part that fits your task:

- [Use the lab on a game](#use-the-lab-on-a-game)
- [Change this repository](#change-this-repository)

## Use the lab on a game

The [README](README.md) says how a game uses the library.

### Start it

Often the person's lab is already open. Work in that one, beside them (their address is 127.0.0.1:7788 unless they say otherwise). To try things alone, start your own in the game's module. It keeps running, so put it in the background.

```sh
go tool feel -hidden -addr 127.0.0.1:7931 -values /tmp/try.json -clips /tmp/try-clips.json ./cmd/mygame
```

- `-hidden`: no window, page or sound. A screen must still be on while the lab starts. On a Mac, `caffeinate -u -t 5` wakes it. Once the lab runs, the screen may sleep.
- `-addr`: use your own port. Send requests to exactly this address. `localhost` is refused.
- `-values` and `-clips`: the lab writes to these files. When you only want to look or try, give it copies of your own. Without the flags it uses `feel.json` and `feel-clips.json` in the current folder. A game may keep its `feel.json` elsewhere: find the file it embeds. A missing file means the defaults in the code.

Stop it with Ctrl-C or `kill`.

### Work beside a person

The values in the game's `feel.json` are tuned by hand and belong to the person. Never change or commit them unless the person asks.

- **Offer, do not change.** `try` makes a version: a set of changes on top of the person's values. Nothing on their screen moves. They flip through the versions in the lab and take or drop them.
- **Look without disturbing.** Film strips and `/api/at` run in a second copy of the game that nobody sees.
- **Wait, do not ask again and again.** `/api/wait` answers when the person did something: took or dropped a version, turned a knob, wrote a note, pointed at a spot.
- **Notes are tasks.** Do what a note asks, then `answer` it with one sentence. A note may hold the spot (`on`) and the values behind it (`keys`).
- **Leave the screen to the person.** Making, changing or removing versions and values never changes which version they see. `play`, `open`, `size`, `show`, `run`, `speed`, `seek`, `start`, `end` and `point` move what they see. Use them only in a lab of your own, or when asked.

The lab refuses to let you change a value that somebody else set, also when it is already committed, or to remove a version, a clip or a note that somebody else worked on, or a version that is on their screen (status 409). It says how to go on.

### Commands

Send one JSON command to `POST /api/do` with the header `X-Feel: yourname`. The name is shown next to what you did. The answer comes when the effect can be seen, so you do not need to sleep. Add `"now":true` to get it as soon as the command is accepted.

Success is 200 with `{"cur":0,"pos":30,"message":"","last":12}`: the open clip (-1 while the game is open to play), the tick, any message, and the number to wait from (see below). Your own newest `set` may be missing in it for a second. An error is plain text and says what to do. 400 means the command is wrong. 409 means that somebody else set this value. 500 means the game stopped or the build failed. 504 means it was not done after 60 seconds.

A tick is one update of the game. `tps` in the state says how many there are in a second. "Play" below means the game is open to play and not looping a clip. A number is `[12]`, a curve `[x1,y1,x2,y2]`, a color `[r,g,b,a]` from 0 to 255. Out of range numbers are pulled into range.

**Versions and values**

| `op` | Fields | What it does |
|---|---|---|
| `try` | `text`: name, `why`: one sentence, `values`: `{"key": [12]}` | Makes a version. The answer has its letter in `version`. Without `values` it copies what is on screen. |
| `set` | `key`, `value`, `version` | Changes a value of that version, or of `yours`, the person's values. Without `version`, it changes what is on screen. `"from": [8]` says which value you mean to replace, and is needed when somebody else set it. |
| `name` | `version`, `text`, `why` | Changes a version's name or reason. |
| `show` | `text`: a letter, `yours` or `before` | Puts a version, the person's values, or the last commit on screen. |
| `take` | `text`: a letter | Puts the version's changes into the person's values, and so into the file. This is the person's choice to make. |
| `drop` | `text`: a letter | Removes the version. |
| `back`, `forward` | | Takes back your own last step, or does it again. |
| `restore` | `n`: number in `history` | Puts the values back to how they were after that step. 0 is when the lab started. |
| `undo` | `key`, `version` | Puts one value back to the last commit, or takes it out of the version. |
| `undoAll` | `version` | The same for all values. |

**Notes**

| `op` | Fields | What it does |
|---|---|---|
| `note` | `text`, `clip`, `at`: tick, `on`: `[x,y]`, `keys` | Adds a note to a clip. Without `clip` and `at`: here and now. |
| `answer` | `clip`, `n`: the note's `n`, `text` | Answers a note and marks it done. |
| `unnote` | `clip`, `n`: the note's `n` | Removes a note of your own. |

**The game and its clips**

| `op` | Fields | What it does |
|---|---|---|
| `play` | | Starts a new game to play. |
| `press` | `text`: element id | In play only. Presses an element from `elements`. |
| `keep` | `n`: seconds | In play only. Makes a clip of the last `n` seconds and opens it. |
| `moment` | `n`: number in `moments` | In play only. Makes a clip of that moment and opens it. |
| `open` | `n`: clip number, from 0 | Opens a clip and loops it. |
| `size` | `n`: number in `sizes` | Changes the screen and starts again. |
| `rebuild` | | Builds the game again after a code change. |
| `run` | `on` | Plays or pauses the clip. |
| `speed` | `n`: 0.05 to 2 | Sets the speed of the clip. 1 is normal. |
| `seek` | `n`: tick in the clip | Pauses at that tick. |
| `start`, `end` | `n`: ticks to move, + or - | Moves the start or the end of the clip. |
| `rename`, `delete` | `text` for the new name | Renames the open clip, or deletes it if you made it. |
| `point` | `on`: `[x,y]`, or `text`: element id | Does what a click in the game window does: pauses, and finds the values behind the spot. |
| `glow` | `key` | Lights up in the window what this value changes. Only after `point`. |

### Wait for the person

`GET /api/wait?after=12` with your `X-Feel` header answers as soon as somebody else has done something after number 12:

```json
{"last": 14, "events": [{"n": 14, "by": "person", "do": "take", "version": "B", "changes": [{"key": "door.slideTime", "from": [0.5], "to": [0.3]}]}]}
```

An event for a note has its number in `note`, and `clip`, `text`, `on` and `keys`. Ask again with the new `last`. It waits 50 seconds, or `&for=300`, and then answers without events. Without `after` it gives the current `last` at once. A turned knob is told one second after it stops.

### Look

`GET /api/strip.png` is a film strip: pictures of a clip at evenly spaced ticks, each with its time. Read it left to right, then top to bottom. All fields are optional.

| Field | Meaning |
|---|---|
| `clip`, `size` | Numbers. Without them: as on screen. |
| `version` | `yours`, `before` or letters, with commas: `yours,A,B`. Each gets its own row, with the same ticks below each other. |
| `n`, `from`, `to` | How many pictures (1 to 24, up to 8 with several versions) and from which tick to which. |
| `crop` | `x,y,w,h` or an element id. Shows only that part, larger. Use it: small pictures cost you less. |

`GET /api/at?x=864&y=1215&tick=60` finds the values behind a spot by changing each one a little and looking at what moves. `?element=door` asks for a whole element. It also takes `clip`, `size` and `version`. Each answer in `values` has the `key`, its `value`, the `share` of the picture it changes and the `box` around that. The smallest comes first, because it says the most about the spot. It takes a few seconds, and up to half a minute in a big game or a moment far into a run, so try `/api/state?find=` first when you can guess the name. A `message` in the answer says when the lab ran out of time before it had checked everything. An element id that is not there gets a list of those that are. Values that change nothing at that very tick, such as a sound or a movement that is already over, are not found.

Places are in the coordinates the game draws in, which are `screen` wide and high.

`GET /api/frame.png` is the picture that the person sees now.

### State

`GET /api/state` returns JSON. `?find=door` lists only the values whose key contains that text, which keeps the answer short.

| Field | Holds |
|---|---|
| `knobs` | One entry for each value the game has read: `key`, `kind` (number, color or curve), `unit`, `value` on screen, `before`, `by`, `def`, `varies` when the game reads it with more than one default (`def` is then one the screen uses, and a tuned value replaces them all), `limits` if there are any, `where` (file and line), `part` (how much of the clip uses it, from 0 to 1) |
| `showing`, `versions` | What is on screen (`yours`, `before` or a letter), and every version with its `changes` |
| `last`, `history` | The number to wait from, and the last 40 steps |
| `clips`, `cur` | Clip names, and the open one (-1 in play) |
| `pos`, `len` | The tick on screen, and the length of the open clip |
| `marks`, `notes` | Presses and named moments in the clip, and its notes |
| `point` | The spot the person points at, and its values |
| `elements`, `moments` | In play: what can be pressed, and what happened so far |
| `screen`, `sizes`, `size` | The width and height the game draws in, the screens to choose from, and the one in use |
| `ready`, `message`, `missing` | Whether a game is running, what went wrong, and an element id a press could not find |
| `linked` | `false` when the game does not use the library, so there is nothing to tune |
| `share` | `changes` since the last commit and all `notes`, ready to report |

A value appears in `knobs` once the game or a clip has read it. The lab replays every clip unseen when it starts, so give it a few seconds. A value that is still missing is in no clip.

### Example: offer two versions and wait for the choice

```sh
url=http://127.0.0.1:7788
send() { curl -sS -H 'X-Feel: claude' -d "$1" $url/api/do; echo; }

curl -sS "$url/api/state?find=door"
send '{"op":"try","text":"Quick","why":"Opens in half the time.","values":{"door.slideTime":[0.25]}}'                         # version A
send '{"op":"try","text":"Bouncy","why":"Goes a little too far and comes back.","values":{"door.slideCurve":[0.34,1.56,0.64,1]}}'  # version B
curl -sS -o /tmp/strip.png "$url/api/strip.png?clip=0&version=yours,A,B&n=6&crop=door"   # check them yourself
last=$(curl -sS -H 'X-Feel: claude' $url/api/wait | sed 's/.*"last":\([0-9]*\).*/\1/')
curl -sS -H 'X-Feel: claude' "$url/api/wait?after=$last&for=100"
```

With no clips yet, make one in a lab of your own: `play`, then `press` some ids from `elements`, then `keep`.

### What you cannot judge

The pictures show layout, color and where things are at each time. They do not let you hear the sound or feel the motion. You cannot tell whether something feels good. Say what you changed and what you saw, and let the person decide.

## Change this repository

Check every change:

```sh
go vet ./... && go vet -tags ebitenginevmguest . ./examples/... && go test ./... && go test -tags ebitenginevmguest .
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
