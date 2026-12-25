# Changelog

## Unreleased

## v0.3.1 - 2026-12-25

- Fixed: in a game with hundreds of values, pointing ran out of time before it reached curves and plain numbers that act on movement. It now tries them first, and says so when it runs out of time.
- Fixed: a value that the game reads with another default in each place showed the first default it had read, and setting it to that number wrote nothing. The lab now shows a default that is on screen, and once it has read two of them it keeps any number you set.
- Fixed: the names of moments close together were printed over each other above the clip. They now stack.

## v0.3.0 - 2026-12-23

- Sliders and number fields replace the knobs. Each value is one line, and its slider opens when the pointer is over it. Nothing around it moves.
- The Up and Down keys in a number field change it in small steps, and Shift makes them finer.
- Double-click no longer undoes a value. The ↺ button does.

## v0.2.0 - 2026-12-23

The first version with a tag. It includes everything under v0.1.0.

### The lab

- Click anything in the game window to see the values behind it. Moving over a value lights up what it changes.
- Versions: try ideas on top of your values, flip between them, take one or drop it. They are kept in `feel.versions.json`.
- "Hide names" mixes the versions, your values and the last commit up for an honest comparison.
- Undo and redo for every step, with Cmd+Z or Ctrl+Z. A history shows who changed what, and you can go back to any step.
- Notes remember the spot and its values, and can be answered.
- "Copy changes" is always in reach, and copies short lines that people can read. The JSON is still on the page.
- The lab knows the values of all clips from the start.
- Keys for playing, stepping and flipping, also in the game window.
- The page shows the values that are on screen, also for the last commit. Color codes can be typed.
- Fixed: a paused picture did not show a changed value that the game only reads in `Update`.
- Fixed: a typed number that was pulled into range still showed as it was typed.

### For scripts and agents

- `try`, `show`, `take`, `drop` and `name` for versions, `back`, `forward` and `restore` for steps, `answer` for notes, `point` and `glow` for spots.
- The `X-Feel` header holds the name of who sends a command.
- `/api/wait` answers when somebody else did something.
- `/api/at` finds the values behind a spot or an element.
- Film strips no longer move the clip on screen. They can show several versions below each other, another clip or screen, and only a part of the picture.
- `/api/state?find=` lists only some values.
- **Changed:** `set`, `undo` and `undoAll` are refused with status 409 when they would change a value that somebody else set. They need `from`, the value that you mean to replace.
- **Changed:** `unnote` takes the lasting number of a note, `n` in `notes`, and not its place in the list.

## v0.1.0 - 2026-12-23

The first version. It was never tagged, so install v0.2.0.

### The library

- Tune numbers, sizes, times, colors and easing curves in an Ebitengine game. They are saved in `feel.json`, which the game embeds.
- One shared value, `allMotion.time`, stretches every animation at once.
- Report what can be pressed and name other moments, so the lab can replay them.
- Replays are the same every time, with fixed time steps and a fixed random seed.

### The lab

- Play the game, choose anything you pressed and loop it. Change values while it runs.
- A compact panel of knobs. The values the clip uses come first.
- Compare your changes with the last commit.
- Desktop, iPhone and iPad screens, with touch and safe areas.
- Slow motion, pause and seek.
- Notes on clips, and a summary of changes to copy.
- Rebuild after a code change.
- Edit `feel.json` by hand while the lab is open.

### For scripts and agents

- An HTTP API with the lab's state, the current picture and every command.
- A command answers when you can see its effect.
- Film strips: several moments of a clip in one picture.
- `-hidden` runs the lab without a window, page or sound.
