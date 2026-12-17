---
name: deepgram
description: "Use Deepgram for speech to text (Nova) and text to speech (Aura): transcribe audio or video, generate word-level timestamps for captions, synthesize narration, and manage multiple API keys. Use when a task needs a transcript, captions, a voice-over, or audio analysis."
---

# Deepgram

Two products, one key: `POST /v1/speak` (TTS) and `POST /v1/listen` (STT). Auth is
`Authorization: Token <key>`.

## Keys

Keys live in `~/.config/smc/deepgram.toml` (mode 0600), never in a repo, never printed:

```toml
default = "primary"

[keys.primary]
label = "personal"
api_key = "..."

[keys.client]
label = "client project"
api_key = "..."
```

Load one without echoing it:

```bash
key=$(python3 -c "import tomllib,pathlib;d=tomllib.loads(pathlib.Path.home().joinpath('.config/smc/deepgram.toml').read_text());print(d['keys'][d['default']]['api_key'])")
```

Use `keys.<name>` when a task is billed to a specific project. A `401` means the key is
invalid or revoked: try another entry, then rotate.

## Text to speech

```bash
curl -s -X POST "https://api.deepgram.com/v1/speak?model=aura-2-thalia-en&encoding=mp3" \
  -H "Authorization: Token $key" -H 'Content-Type: application/json' \
  -d '{"text":"Hello from the pipeline."}' -o out.mp3
```

- Always set `encoding`, `container` and `sample_rate` explicitly; the docs disagree on defaults.
- `mp3` is 22.05 kHz; `linear16` + `wav` supports 8/16/24/32/48 kHz; `opus` is 48 kHz in `ogg`.
- Voices: Aura-2 covers English (US/GB/AU/IE/PH), Spanish, German, Dutch, French, Italian and
  Japanese. There is no Arabic or Urdu voice: use another provider for those.
- REST allows `speed` 0.7 to 1.5.
- Price is per character (~$0.03 per 1k for Aura-2), so cache aggressively:
  `sha256(model|encoding|sample_rate|speed|text)` as the filename, plus a JSON sidecar
  with the ffprobe duration.

## Speech to text

```bash
curl -s -X POST "https://api.deepgram.com/v1/listen?model=nova-3&smart_format=true&punctuate=true" \
  -H "Authorization: Token $key" -H 'Content-Type: audio/mpeg' \
  --data-binary @out.mp3
```

- Send audio bytes with the right `Content-Type`, or `{"url": "https://..."}`.
- `smart_format=true` gives readable transcripts; `words` in the response carries
  per-word `start`/`end`/`confidence`, which is what caption animation needs.
- `diarize_model=latest` separates speakers (batch only for v2).
- Video files are fine, but a container Deepgram cannot decode fails with
  `400 failed to process audio`: extract audio first (`ffmpeg -i in.mp4 -vn -c:a libmp3lame out.mp3`).
- An empty transcript with a `200` usually means silence, not a bug.
- Rate limits are per project: 50 concurrent pre-recorded / 150 streaming for Nova-3.

## In this pipeline

- Captions: STT with word timestamps, then the `remotion-captions` skill consumes them.
- Narration: TTS into the content-addressed cache, then hardlink into
  `subprojects/<name>/public/tts/` and set `durationInFrames` from the cached duration.
- Go: `net/http` is enough for one-shot REST; use `github.com/deepgram/deepgram-go-sdk/v3`
  only for the WebSocket streaming path.

## Verify before claiming success

```bash
curl -s -o /tmp/dg.mp3 -w '%{http_code} %{content_type}\n' ... # TTS
curl -s -X POST ".../v1/listen?..." -H "Authorization: Token $key" --data-binary @/tmp/dg.mp3
```

A TTS round trip through STT is the cheapest proof that both directions and the key work.
