# Stories format

A product's directory holds `stories.yml` and `drive.mjs`.

## stories.yml

```yaml
product: photo sorter          # shown in reports
kind: pwa                      # web | pwa | cli | tui | gui | game
color_scheme: dark             # optional: light | dark, for every web run

start:                         # how capture starts the product (web, pwa)
  command: go run ./cmd/sorter -demo 200 {tmp}/staging   # {tmp}: a fresh temp dir
  cwd: ../..                   # optional, relative to this file; default: the git top level
  env: { SORTER_LOG: debug }   # optional
  url: http://localhost:9092
  ready: /api/v1/items         # polled until it answers 2xx
  timeout_s: 240

surfaces: [phone, ipad-landscape, desktop]   # default for stories that name none
drive: drive.mjs                              # default

interface:                     # optional; see tradeoffs.md
  chosen: installed PWA on iPad and Mac
  considered: [native SwiftUI app, TUI]
  why: one code base for every screen; the spike measures whether it is fast enough

stories:
  - id: cull-a-card            # unique; names the drive function and the evidence folder
    title: Cull a card in the loupe
    as: a photographer back from a shoot
    want: to step through every frame and pick or reject each with one key or swipe
    so: only the keepers go on to editing
    surfaces: [ipad-landscape, phone, desktop]
    criteria:
      - The photo fills most of the screen; bars don't cover it
      - Pick or reject shows on the photo at once
```

Surfaces for `web` and `pwa`: `phone` (iPhone 15), `phone-landscape`, `ipad-portrait` and `ipad-landscape` (iPad Pro 11), `desktop` (1440x900), `desktop-small` (1024x700), and only `terminal` for `cli` and `tui`; capture refuses a surface that doesn't fit the kind, in the file or in `--surface`. Phone and iPad surfaces have touch and get the touch-target check.

### Writing criteria

- Judgeable from a shot by someone who has not read the code.
- One thing each. "Filtering is one control and shows a count" is two criteria.
- About what a person sees or can do, not about state: "the pick shows on the photo", not "flag is 1".
- Name the surface when it only applies there.
- Include the unhappy path the story implies: an empty result, a failed save, an undo.

## drive.mjs

```js
export async function reset({ request, baseUrl, story, surface }) {
  // optional: put the product back to a known state before every run
  // (request is a Playwright APIRequestContext with baseURL set).
  // For cli and tui products it gets { term, story, surface: 'terminal' }.
  // A reset that throws fails that one run, like a drive function.
}

export const stories = {
  async 'cull-a-card'({ page, context, shot, swipe, surface, touch, baseUrl, story, expect }) {
    await page.goto('/');                       // relative to start.url / --base-url
    await shot('grid', 'the card as it opens');
    if (touch) await page.locator('.cell').first().tap();
    else await page.keyboard.press('Enter');
    await shot('loupe');
    expect(await page.locator('#loupe').isVisible(), 'loupe did not open');
  },
};
```

- `shot(name, note?, { fullPage?, settle_ms? })` waits `settle_ms` (250 by default), screenshots, and runs the automatic checks. Name shots for what they show; the judge cites them by name.
- `expect(cond, message)` stops the story with that message, shoots the screen, and marks the run failed. Use it for what the story can't go on without, never for criteria: criteria are judged from the shots.
- Drive like the person: on `touch` surfaces use `tap()` and swipes, not keys, unless the story says the person has a keyboard. When a surface has no way to do a step, let the drive fail with a message that says so: that is the finding.
- `swipe(dx, dy)` drags one finger from the middle of the viewport by that many CSS px (negative `dx` is a swipe left), through CDP touch events, since Playwright has `tap()` but no swipe.
- Poll for asynchronous results (a batched save) for a few seconds instead of a fixed sleep.

### cli and tui

The function gets `{ term, shot, surface: 'terminal', story, expect }`:

```js
async 'list-hosts'({ term, shot, expect }) {
  const r = await term.run('fleet hosts --format table', { cols: 100 });
  expect(r.code === 0, r.stderr);
  await shot('table');                     // saves the last transcript
},
async 'browse-logs'({ term, shot }) {
  term.tmux.start('fleet logs --tui', { cols: 120, rows: 36 });
  await new Promise((r) => setTimeout(r, 1000));
  term.tmux.capture(); await shot('opened');
  term.tmux.keys('/', 'error', 'Enter');
  term.tmux.capture(); await shot('filtered');
},
```

Text shots get a `wide-lines` check (lines over 100 columns).

## Automatic checks

Run on every web shot and listed per surface in `report.md`:

| Check | Raised when |
|---|---|
| `horizontal-overflow` | The page is wider than the viewport |
| `small-touch-targets` | On touch surfaces, a visible control is under 44x44 CSS px |
| `clipped-text` | A visible leaf element's text is cut off by overflow or ellipsis |
| `unlabeled-controls` | A button, input or select has no text, label, title or aria-label |
| console | A console error, an uncaught exception or a failed request |
