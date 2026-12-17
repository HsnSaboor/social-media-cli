---
name: remotion-index
description: "Router for every Remotion skill on this machine: official Remotion skills, Remocn component skills, our project hierarchy and our Holdframe renderer. Use when a task creates, edits, previews or renders a video in React/Remotion."
---

# Remotion index

Three packs with three different jobs:

- **Official Remotion skills** teach correct Remotion code (API, markup, rendering, Studio).
- **Remocn skills** decide what goes on screen (tuned components, transitions, taste rules).
- **Our skills** decide where the project lives, how it renders fast, and how voice and
transcripts are produced.

Load the matching skill before writing code; do not hand-roll what a pack already owns.

## Load order

1. `remotion-best-practices` when you are unsure which official skill applies.
2. `remotion-video-projects` for the project hierarchy and the edit-preview loop.
3. `remocn` (component choice) or `video` (whole brief to storyboard) for design.
4. `remotion-studio` to preview, `remotion-render` to export.
5. `deepgram` for narration (TTS), transcripts and caption timings (STT).
6. `faster-remotion` only for long, mostly-static foreground films.

## Official Remotion skills

| Skill | Owns |
| --- | --- |
| `remotion-best-practices` | The official router: start here when unsure |
| `remotion-create` | Scaffolding a new project or composition, opening the preview |
| `remotion-markup` | Composition markup: animation, layout, typography, media, effects, audio, fonts, timing |
| `remotion-studio` | Running Remotion Studio (flags, ports) |
| `remotion-render` | Rendering video, stills, OpenTimelineIO export, input props, license key |
| `remotion-captions` | Transcribing, importing, displaying and animating captions |
| `remotion-maps` | Static maps, Mapbox, MapLibre, MapTiler, CesiumJS flyovers |
| `remotion-elements` | Installing Elements (reusable video components) with `npx remotion elements` |
| `remotion-interactivity` | Structuring markup so layers, timing and styles are editable in Studio |
| `remotion-saas` | Embedding Remotion in an app: `<Player>`, rendering, Vue/Angular/Svelte |
| `remotion-multimedia` | Browser multimedia with Mediabunny (metadata, duration, frames) |
| `remotion-docs` | Looking up current Remotion docs |
| `remotion-license` | Licensing questions and terms |
| `remotion-upgrade` | Upgrading Remotion packages and installed skills |

## Remocn skills (community, design taste)

Remocn is a shadcn-style registry of Remotion components: `npx shadcn@latest add @remocn/<name>`.
Catalog and docs live at remocn.dev.

| Skill | Owns |
| --- | --- |
| `remocn` | Picking, installing and composing Remocn components; the two tiers (`remocn` animation, `remocn-ui` primitives); component API |
| `video` | A whole video brief: storyboard, project setup, install and compose, render check, handoff |
| `setup` | Preparing a project for Remocn: `components.json`, `@/*` path alias, `remotion.config.ts` alias |
| `add` | Installing exactly one component and showing how to use it |
| `changelog` | Turning a release into a short changelog video |

## Our skills

| Skill | Owns |
| --- | --- |
| `remotion-video-projects` | The on-disk hierarchy `~/remotion/<project>/<subproject>`, the per-project design system, compositions, assets, the agent loop |
| `faster-remotion` | Holdframe: hold-memoized rendering with our Go renderer, its manifest schema and honest limits |
| `deepgram` | Narration with Aura TTS, transcripts and word timestamps for captions with Nova STT, multiple API keys and the audio cache |

## Recipes

**New video from a brief**
1. `remotion-video-projects` to create `~/remotion/<project>/<subproject>` inside the workspace.
2. `remotion-create` for the project skeleton, then `remotion-markup` for the composition.
3. `remocn` / `video` for designed components instead of improvised animation.
4. `remotion-studio` to preview, `remotion-render` to export.

**Edit an existing composition**
1. `remotion-video-projects` to locate the subproject.
2. `remotion-markup` (+ `remotion-interactivity` if it must stay editable in Studio).
3. `remotion still ... --frame=N`, look at the PNG, repeat.

**Long recitation-style film**
1. `remotion-video-projects` for the project.
2. Build the transparent `-FG` composition (`remotion-markup`).
3. `faster-remotion` for the hold-memoized render, then compare against `remotion-render`.

**Captions, maps or embedding in an app**
- Captions: `deepgram` (STT with word timestamps) then `remotion-captions`. Maps: `remotion-maps`. Player/product integration: `remotion-saas`.

**Narration**
1. `deepgram` to synthesize each line into the content-addressed cache.
2. `remotion-markup` to place the audio and size the scene from the cached duration.
3. `remotion-render` or `faster-remotion` for the export.

## Rules

- A Remocn component beats a hand-written animation; a design-system component beats both inside one project.
- Keep colors, type and spacing in the project design system, never inline in a subproject.
- The foreground composition stays transparent (RGBA) and at the project's aspect ratio.
- Verify by rendering a still and looking at it, not by trusting the code.
- `faster-remotion` is exact only for foreground states its hold map models (see its honest limits).
