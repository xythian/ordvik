# Judging

The judge reads the stories and the shots, never the code, and fills `report.md`.

## Per criterion, per surface

| Verdict | When |
|---|---|
| **met** | A shot shows it plainly |
| **partly** | Shown, but with a gap a person would notice (works, but hidden, slow to find, or only one of two parts) |
| **not met** | A shot shows it isn't so, or the drive failed because the surface has no way to do it |
| **not shown** | No shot can decide it: fix the drive script and re-run; never leave this in a final report |

Each cell gets the verdict; the Evidence column names the deciding shot as `surface/shot-name` and, for anything short of met, one line on what is wrong. Judge what a person sees: if a pick is saved but nothing on screen says so, the criterion "the pick shows at once" is not met.

## The automatic checks

Triage each listed check into one of:

- **finding**: it hurts this story on this surface (the only way to do the job is a 25 px button on a phone);
- **noise**: it doesn't (a 32 px control on a desktop-only bar, a label cut off by design with the full text on hover).

Findings go in the story's quality notes with the shot; noise is dropped from the final report.

## Quality notes

After the criteria, look at each story's shots as a whole and note, with a shot each, anything a careful designer would raise that the criteria don't cover. Look for:

- **Hierarchy**: is the thing the person came for the biggest and clearest thing on screen?
- **State**: does the screen say what mode it is in, what is selected, what filter is on, what just happened?
- **Feedback**: after each action, does something visibly change? Is a slow load shown as loading, not as blank?
- **Reach**: on touch, are the controls for the story's main job reachable and big enough; does anything depend on hover or a key?
- **Fit**: wrapping, crowding, wasted space, text cut off, content under bars, on each surface.
- **Contrast and states**: pressed, focused and disabled controls still readable; nothing white-on-white after a tap.
- **Consistency**: the same action looks and works the same in every view.
- **Errors and empties**: what an empty result or a failed action looks like.

Keep notes specific: "phone `after-reload`: the Undo button stays highlighted cream with its label nearly invisible after a tap", not "contrast could be improved".

## The verdict

End `report.md` with:

1. A count: criteria met, partly, not met, per surface.
2. The three to five findings that matter most, worst first, each with its shot and the story it blocks.
3. What emulation could not show and a person should check on the device (Safari-only behaviour, install, feel and speed).

A product passes when every criterion is met on every surface its story names. A "partly" is a finding to fix or a criterion to argue about with the user, not a pass.
