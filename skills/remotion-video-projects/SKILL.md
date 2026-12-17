---
name: remotion-video-projects
description: "Author and edit Remotion video projects in code: scaffold a subproject under ~/remotion/<project>/<subproject>, reuse the project design system, register compositions, preview in Remotion Studio, render stills to check frames, and use assets, audio and TTS. Use when a task creates or edits a video, motion graphics, or a Remotion composition."
---

# Remotion video projects

Content lives outside the code repo:

```
~/remotion/<project>/          # a brand, channel or app: personal, saas, yt-channel
  package.json                 # bun workspace root (workspaces: ["subprojects/*"])
  design-system/               # shared components, tokens, fonts
  assets/                      # logos, images, music, screen recordings
  subprojects/<name>/          # one Remotion project = one video
    package.json
    remotion.config.ts
    src/index.ts               # registerRoot(RemotionRoot)
    src/Root.tsx               # <Composition id=... />
    src/compositions/
    public/                    # staticFile() assets for this video
    out/
```

Subprojects depend on the project-level design system (`@<project>/design-system`)
through the workspace. Always import its components and tokens instead of hardcoding
colors, type or spacing.

The official Remotion skills (`remotion-best-practices`, `remotion-markup`,
`remotion-render`, `remotion-studio`, `remotion-captions`, `remotion-maps`,
`remotion-elements`, `remotion-interactivity`, `remotion-saas`, `remotion-docs`,
`remotion-multimedia`, `remotion-license`, `remotion-upgrade`) are installed. Load them
for API specifics; this skill owns the project hierarchy and the agent loop.

## Composition essentials

```tsx
// src/index.ts
import { registerRoot } from 'remotion';
import { RemotionRoot } from './Root';
registerRoot(RemotionRoot);

// src/Root.tsx
export const RemotionRoot: React.FC = () => (
  <>
    <Composition id="Film" component={Film} durationInFrames={900} fps={30} width={1080} height={1920} defaultProps={{}} />
  </>
);
```

Assets in `public/` are addressed with `staticFile('/bg/clip.mp4')`. Media comes from
`@remotion/media` (`<Video>`, `<Audio>`); images use `<Img>`. Give every composition a
transparent foreground twin (`Film-FG`) when faster-remotion will render it.

## Agent loop

1. Edit the TSX.
2. Render one frame: `bunx remotion still src/index.ts Film out/frame.png --frame=90`.
3. Look at the PNG. Repeat.
4. Preview interactively: `bunx remotion studio src/index.ts --port 3000 --no-open`.
5. Full video: `bunx remotion render src/index.ts Film out/film.mp4 --concurrency=8`,
   or `faster-remotion` when the project has a manifest (see the faster-remotion skill).

Long renders are better handed to a background process and polled, not run inline.

## Audio and TTS

Deepgram TTS is cached by `sha256(model|params|text)` under `assets/tts/<hash>.mp3` with
a JSON sidecar holding the duration from ffprobe. Hardlink or copy referenced files into
`subprojects/<name>/public/tts/` so the composition stays deterministic, and set
`durationInFrames` from the cached duration rather than measuring at render time.

## Pitfalls

- `calculateMetadata` runs per render; keep it deterministic (no network).
- `<Video>` under Remotion needs the frame-accurate `trimBefore`/`durationInFrames`, not CSS tricks.
- `public/` is per subproject, not shared; copy shared assets at build time.
- Remotion is not installed globally on this machine: install it in the project (`bun add remotion @remotion/cli`).
