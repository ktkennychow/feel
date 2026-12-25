# feel

Tune how an [Ebitengine](https://ebitengine.org) game feels, by hand and while it runs: animation, look and sound.

The feel lab runs your game in a window, loops the moment you want to work on, and gives you a slider or another control for every value that moment uses. What you change is saved to one file, `feel.json`, which the game reads.

## Use it in a game

Add the library and the lab to the game's module:

```sh
go get github.com/ktkennychow/feel
go get -tool github.com/ktkennychow/feel/cmd/feel
```

**1. Wrap a value where the game uses it**, the way you would add a log line.

```go
radius := feel.Px("tile.radius", 8)                   // a size, 8 by default
slide := feel.Seconds("shuffle.slideTime", 0.4)       // a length of time
gold := feel.Color("colors.gold", color.RGBA{230, 181, 102, 255})
loud := feel.Num("sounds.shuffleVolume", 1, 0, 2)     // any number, here from 0 to 2
x := from + (to-from)*feel.Ease("shuffle.slideCurve", elapsed/slide, feel.EaseInOut)
```

There is nothing to register. The lab finds the value the first time the game reads it, together with its file and line. When you give a lowest and highest value, a tuned value never leaves that range, not even when someone edits the file by hand. Use them for a number the game divides by.

**2. Load the tuned values.** Start with a file that holds `{}`.

```go
//go:embed feel.json
var tuned []byte

func init() {
	if err := feel.Load(tuned); err != nil {
		panic(err)
	}
}
```

**3. Let the lab control time and chance**, so that a replay is exactly the same every time.

```go
dt = feel.Step(dt)                              // once per Update
rng := rand.New(rand.NewSource(feel.Seed(seed)))
```

**4. Say what is on screen**, from the one place that knows, such as the code that draws every button.

```go
feel.Element(button.ID, button.Label, x, y, w, h)
```

Clips then press a button by its id and not by its position. One clip works on every screen size, and new buttons need no extra work.

Moments that no press starts can be named: `feel.Action("round won")`.

**5. Open the lab** from the game's module.

```sh
go tool feel ./cmd/mygame
```

Every step is optional. A game that does nothing at all can still be played, recorded and looped.

## In the lab

Play the game in the window. Everything you press is listed on the page. Choose one to loop it. Pick a screen to see the same clip on a phone or tablet. Phones get touches and a safe area (`feel.SafeArea`).

**Point.** Click anything in the game window while a clip loops. The clip pauses, and the page shows the values behind that spot. Move over one of them, and the window lights up what it changes. The lab finds this out by itself: it changes each value a little in a second copy of the game and looks at which pixels move.

**Try.** Press `+` for a new version and change values there. Your own values stay as they are. Flip between versions while the clip runs, and take the one you like. "Last commit" is always there to compare with. "Hide names" mixes them all up, so that you judge with your eyes only.

**Go back.** Every move of a slider is one step. Cmd+Z or Ctrl+Z takes it back. The history lists the last steps, and you can go back to any of them.

**Tell.** Write what no control can fix into a note. It remembers the moment, the spot you pointed at and the values there. A coworker or an agent can answer it.

These keys work in the game window while a clip is open, and on the page:

| Key | What it does |
|---|---|
| Space | Play or pause |
| Left, Right | One tick back or forward |
| 0, 1, A to Z | Last commit, your values, or that version |
| Enter | Take the version on screen |
| Cmd+Z or Ctrl+Z, with Shift | Take back a step, or do it again |
| Escape | Clear the spot |

After a code change, choose "Rebuild after a code change".

## Files to share

| File | Holds |
|---|---|
| `feel.json` | Values that differ from the defaults in the code. The game ships with it. |
| `feel-clips.json` | Your clips and notes. The game does not use it. |
| `feel.versions.json` | Versions you have not taken or dropped yet. It is gone when there are none. The game does not use it. Add it to `.gitignore`. |

All are small, sorted and easy to review. Open only one lab on the same files. "Copy changes" gives one line for each change, with old value, new value, and file and line, and one for each note. It is ready to paste to a coworker or an agent.

You can edit `feel.json` by hand while the lab is open. The lab picks the change up within a second and keeps it when it saves its own.

Flags: `-values` and `-clips` choose other files, `-window 640x480` sets the size of the Desktop screen, `-addr` moves the page, and `-hidden` runs the lab without a window, page or sound.

## For scripts and agents

A coding agent can work in the lab at the same time as you, over HTTP. It offers versions that you flip through and take or drop. It sees your notes and what you point at. What it looks at never moves your picture, and it cannot change a value or a version you have set without saying so. Everything it does has its name on it.

[AGENTS.md](AGENTS.md) lists the commands, the pictures and an example.

## Versions

To install one version:

```sh
go get github.com/ktkennychow/feel@v0.3.0
```

The game and the lab always use the same version, because both come from the game's `go.mod`. While the version starts with `0.`, a new minor version (`0.2.0`) may change the API or the files. A patch (`0.1.1`) never does. [CHANGELOG.md](CHANGELOG.md) says what changed.

## Good to know

- Values that are read once at start need one more line: compare `feel.Version()` to know when to build them again.
- Read a value where you use what was made from it, not only where you make it. A cached picture can be keyed by the values themselves: the lab then sees that they are on screen, and only the pictures that changed are made again. Reading costs next to nothing.
- A key holds one tuned value. If each level reads it with its own default, tuning it makes all levels the same. Give each level its own key to tune them apart.
- Nothing of the lab is in a normal build. There, reading a value is a map lookup.
- A clip replays from the start of the game, so clips recorded in the first minutes loop best.
- Pointing needs a game that draws the same moment the same way twice. Values that change nothing at that moment, such as a sound, are not found.
- The lab uses Ebitengine's `exp/vmhost`, which is experimental. The game and the lab must use the same Ebitengine version (2.10 or later). The lab runs on macOS, Linux and Windows. It has only been tried on macOS.

## Change feel itself

```sh
go vet ./... && go vet -tags ebitenginevmguest . && go test ./... && go test -tags ebitenginevmguest .
```

`link.go` is only built into a game that the lab runs, so it needs its own `go vet` and `go test`.

To try a change in a game before you publish it, run `go work init . ../feel` in the game's folder. Delete `go.work` afterwards, and keep it out of git.

[AGENTS.md](AGENTS.md) has the rules for changes and the release steps.

## License

[MIT](LICENSE)
