# feel

Tune how an [Ebitengine](https://ebitengine.org) game feels, by hand and while it runs: animation, look and sound.

The feel lab runs your game in a window, loops the moment you want to work on, and gives you a knob or another control for every value that moment uses. What you change is saved to one file, `feel.json`, which the game reads.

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

- Play the game in the window. Everything you press is listed on the page. Choose one to loop it.
- Pick a screen to see the same clip on a phone or tablet. Phones get touches and a safe area (`feel.SafeArea`).
- Values that only this moment uses come first. The rest of the screen follows.
- "Before" and "Now" switch between the last commit and your changes.
- Add notes to a clip for things no control can fix.
- A script can get a film strip: one picture that shows several moments of a clip, side by side.
- After a code change, choose "Rebuild after a code change".

## Files to share

| File | Holds |
|---|---|
| `feel.json` | Values that differ from the defaults in the code. The game ships with it. |
| `feel-clips.json` | Your clips and notes. The game does not use it. |

Both are small, sorted and easy to review. "Copy changes" gives a summary with old value, new value, and file and line, ready to paste to a coworker or an agent. An old value of `null` stands for the default in the code, which the lab knows only after the game has read the value once.

You can edit `feel.json` by hand while the lab is open. The lab picks the change up within a second and keeps it when it saves its own.

Flags: `-values` and `-clips` choose other files, `-window 640x480` sets the size of the Desktop screen, `-addr` moves the page, and `-hidden` runs the lab without a window, page or sound.

## For scripts and agents

Everything the page does, a script or a coding agent can do too, over HTTP. [AGENTS.md](AGENTS.md) lists the commands, the pictures and an example.

## Versions

To install one version:

```sh
go get github.com/ktkennychow/feel@v0.1.0
```

The game and the lab always use the same version, because both come from the game's `go.mod`. While the version starts with `0.`, a new minor version (`0.2.0`) may change the API or the files. A patch (`0.1.1`) never does. [CHANGELOG.md](CHANGELOG.md) says what changed.

## Good to know

- Values that are read once at start need one more line: compare `feel.Version()` to know when to build them again.
- Nothing of the lab is in a normal build. There, reading a value is a map lookup.
- A clip replays from the start of the game, so clips recorded in the first minutes loop best.
- The lab uses Ebitengine's `exp/vmhost`, which is experimental. The game and the lab must use the same Ebitengine version (2.10 or later). The lab runs on macOS, Linux and Windows. It has only been tried on macOS.

## Change feel itself

```sh
go vet ./... && go vet -tags ebitenginevmguest . && go test ./...
```

`link.go` is only built into a game that the lab runs, so it needs its own `go vet`.

To try a change in a game before you publish it, run `go work init . ../feel` in the game's folder. Delete `go.work` afterwards, and keep it out of git.

[AGENTS.md](AGENTS.md) has the rules for changes and the release steps.

## License

[MIT](LICENSE)
