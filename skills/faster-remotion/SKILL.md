---
name: faster-remotion
description: "Render Remotion projects quickly with Holdframe (faster-remotion): it renders only the foreground frames that actually change, then composites them over background clips with ffmpeg. Use when a task renders a recitation-style film, compares render speed, or needs the manifest schema and CLI flags."
---

# faster-remotion (Holdframe)

A decoupled renderer: Remotion draws only the foreground frames that change, ffmpeg
holds each frame for its run length and composites background clips plus audio.

```
manifest.json -> hold map -> Remotion (unique RGBA frames)
                     |            |
                     +-> concat --+-> ffmpeg -> out.mp4
background clips ------------------+
```

## Manifest (the contract)

```json
{
  "ref": "string", "surah": 0, "ayah": 0, "ayahEnd": 0,
  "audio": "audio/recitation.opus",
  "pages":   [{"n": 1, "fromWord": 0, "toWord": 5, "startMs": 0, "endMs": 1000, "arabic": "", "translation": ""}],
  "captions":[{"text": "", "startMs": 0, "endMs": 1000}],
  "bg_clips": ["bg/clip.mp4"]
}
```

At least one page and one caption are required, and `audio` must be set. Paths resolve
against `<project>/public`.

## Commands

```bash
faster-remotion render --manifest manifest.json --project . --out out.mp4 \
  --work-dir /tmp/work --keep-fg
faster-remotion render --manifest manifest.json --project . --out out.mp4 --dry-run
faster-remotion pool  --bg-dir public/bg --json
faster-remotion pick  --surah 93 --pages 8 --seed 1
faster-remotion add-bg --url <url> --subject waterfall
```

`render` also takes `--aspect 9:16|16:9`, `--composition`, `--concurrency`, `--fps`,
`--sync-public`, `--skip-remotion`, `--fg-dir`, `--seed`, `--reciter`, `--bg-clips`.

## Honest limits

- The hold map models exactly four foreground changes: reciter opacity, page fades,
  active caption and scale, and the CTA card. It is exact for compositions shaped that
  way; a generic motion-graphics composition needs a state hint first.
- The foreground path was measured pixel-identical to the official renderer
  (1306/1306 frames on the Ad-Duha project), about 3.2x faster, and the full pipeline
  about 8.9x faster. The full composite is not 1:1 yet (background animation path).
- `scaleFilter` assumes 30 fps; keep `--fps 30`.

## When to use what

Use faster-remotion for long recitation films with mostly static foreground.
Use plain `remotion render` for free-form motion graphics or when exact background
parity matters.
