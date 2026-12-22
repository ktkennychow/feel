# Changelog

## Unreleased

## v0.1.0 - 2026-12-23

The first version.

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
