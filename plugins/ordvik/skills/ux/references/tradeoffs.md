# Choosing the interface

A story can be served by a CLI, a TUI, a web app or PWA, a native GUI, a game, or a chat or voice surface, and by a simple or a rich version of each. Make the choice on purpose and record it in `stories.yml`'s `interface:` block, so the next change starts from the reason, not from whatever was built first.

## Ask, for the story

| Question | Leans toward |
|---|---|
| Is the job looking at things (photos, maps, layouts, video)? | A graphical surface: web/PWA or native |
| Is it done at a desk by the operator, often, in a terminal already? | CLI or TUI |
| Is it scripted, piped, run by agents or cron? | CLI first, with stable machine output (`--json`); a richer surface can sit on top |
| Is it a quick glance or one tap away from home (status, approve, ack)? | Phone-sized web/PWA page, a notification, or chat |
| Does it need the device's hardware (camera, Photos library, background, low-latency input)? | Native, or a native shell around web |
| Is it for people other than the operator (family, players, friends)? | Web/PWA with no install step, or the platform they already use |
| Does it run for minutes and need to be watched? | TUI or a live web page, not a CLI that prints at the end |
| Is it play? | A game client, with the same stories written as player goals |

## Rich or simple

Go richer (direct manipulation, live updates, previews, keyboard and touch both) when the story is done often, for long stretches, or on visual material, and the simple version makes the person carry state in their head or switch tools. Stay simple when the story is rare, linear, or mostly automated. A rich surface costs its upkeep across every surface it names: count the surfaces before choosing.

## Record

```yaml
interface:
  chosen: installed PWA on the iPad and Mac, served from home
  considered:
    - native SwiftUI app
    - a TUI over the staging folder
  why: >
    Culling is looking at photos, so it needs a graphical surface. One web
    app serves the iPad, the Mac and a phone without an App Store; the spike
    measures whether it is fast enough to match the native app.
  revisit_when: the spike's timings on the iPad miss 100 ms p95   # optional
```

`choose <story>` writes this block. When the product has none and a PR adds a new surface or drops one, ask for it in review.
