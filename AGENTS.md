# AGENTS.md

Welcome to the **Ramesh** development guide for AI agents and automated contributors. This document outlines project architecture, design system specifications, tech stack conventions, and development workflows.

---

## 1. Project Overview

**Ramesh** is a modern, high-fidelity, cross-platform desktop music player built for macOS, Windows, and Linux. It delivers a studio-grade listening experience combining a lightweight native Go core with a reactive glassmorphic UI.

- **Design System Reference**: [Obsidian Studio on Stitch](https://stitch.withgoogle.com/projects/17794349753785080505?pli=1)
- **Primary Platforms**: macOS (Apple Silicon & Intel), Windows 10/11, Linux (X11 & Wayland)
- **Core Philosophy**: Audiophile-grade precision, fluid 60fps glassmorphic UI, responsive desktop ergonomics, and lightweight native memory footprint.

---

## 2. Tech Stack & Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                 React + TypeScript Frontend                 │
│         (Vite, Obsidian Glassmorphism Design System)        │
└──────────────────────────────┬──────────────────────────────┘
                               │  Wails v3 RPC Bindings & Events
┌──────────────────────────────┴──────────────────────────────┐
│                    Go Backend (Wails v3)                    │
│      (Audio Engine, Library DB, File Scanner, Tag Reader)   │
└──────────────────────────────┬──────────────────────────────┘
                               │
┌──────────────────────────────┴──────────────────────────────┐
│               Native Desktop OS Capabilities                │
│    (macOS Cocoa / Windows Win32-WebView2 / Linux WebKitGTK) │
└─────────────────────────────────────────────────────────────┘
```

### Backend (Go / Wails v3)
- **Framework**: [Wails v3](https://v3.wails.io/) (`v3.0.0-beta.8+`)
- **Language**: Go 1.21+
- **Key Responsibilities**:
  - Native window management (translucent vibrancy backdrops, frameless controls).
  - Audio decoding and streaming pipeline (FLAC, ALAC, MP3, AAC, OGG, WAV).
  - Local music library indexing, tag extraction (ID3v2, Vorbis, MP4 metadata), and SQLite / persistence cache.
  - Exposing services via Wails struct bindings (`application.Service`) and emitting strongly typed runtime events (`application.RegisterEvent`).

### Frontend (React + TypeScript)
- **Framework**: React 18 + TypeScript + Vite
- **Styling**: Vanilla CSS / CSS Modules with Obsidian Studio Design Tokens
- **Runtime**: `@wailsio/runtime` for invoking backend bindings and listening to real-time events.
- **Key Responsibilities**:
  - Library browsing (Albums, Artists, Tracks, Playlists, Discovery Dashboard).
  - Now Playing view (Compact dock bar, expanded card, and immersive Fullscreen mode).
  - Real-time audio visualizer integration.
  - Playlist management, search, and queue control.

---

## 3. Obsidian Studio Design System Specifications

The visual identity is derived directly from the **Obsidian Studio** Stitch design project (`17794349753785080505`).

### 3.1. Color Tokens

| Token | Hex / Value | Role |
|---|---|---|
| `--surface-base` / `background` | `#0b1326` / `#020617` | Deep obsidian canvas background |
| `--surface-container-lowest` | `#060e20` | Inset containers, wells, sliders track |
| `--surface-container` | `#171f33` (5-8% blur) | Main content panels, card backdrops |
| `--surface-container-high` | `#222a3d` | Modals, context menus, elevated surfaces |
| `--surface-container-highest`| `#2d3449` | Hover states, active highlights |
| `--primary` | `#8b5cf6` / `#d0bcff` | **Electric Violet** - Playback active state, primary buttons, accents |
| `--secondary` | `#06b6d4` / `#4cd7f6` | **Cyan** - Volume levels, Hi-Fi badges, visualizer bars |
| `--tertiary` | `#f472b6` / `#ffafd3` | **Pink / Rose** - Favorites, love indicators, accents |
| `--on-surface` | `#dae2fd` | High-contrast primary text (100% / 90% opacity) |
| `--on-surface-variant` | `#cbc3d7` | Muted / secondary text (60% opacity) |
| `--outline` | `#958ea0` (10-20% opacity)| Subtle glass borders & dividers |

### 3.2. Typography

- **Primary UI Font**: `Inter` (sans-serif)
  - `display-lg`: 48px / 700 / -0.02em letter-spacing (Hero headers)
  - `headline-md`: 24px / 600 / -0.01em letter-spacing (Section headers)
  - `title-sm`: 18px / 600 / 24px line-height (Card titles, modal titles)
  - `body-md`: 16px / 400 / 24px line-height (Standard body text)
  - `body-sm`: 14px / 400 / 20px line-height (Secondary descriptions, list rows)
- **Technical Metadata Font**: `JetBrains Mono` (monospace)
  - `label-mono`: 12px / 500 / 0.05em tracking / UPPERCASE (Bitrates, sample rates, timestamps `03:45`, format tags `FLAC 24-bit/96kHz`).

### 3.3. Elevation & Glassmorphic Stacking

- **Level 0 (Base)**: Deep obsidian gradient fill.
- **Level 1 (Cards & Library Panels)**: Semi-transparent charcoal (`rgba(255, 255, 255, 0.05)`) with `40px` backdrop blur.
- **Level 2 (Sidebar & Bottom Player Bar)**: `rgba(255, 255, 255, 0.08)` with `60px` backdrop blur and `1px` subtle top border (`rgba(255, 255, 255, 0.1)`).
- **Level 3 (Popovers / Context Menus / Modals)**: `rgba(255, 255, 255, 0.12)` with `60px` backdrop blur and `1px` inner stroke (`rgba(255, 255, 255, 0.1)`).
- **Ambient Glows**: Soft radial glows (`box-shadow: 0 8px 32px rgba(139, 92, 246, 0.25)`) behind active album art and prominent action buttons.

### 3.4. Layout Hierarchy

- **Sidebar**: Fixed width `260px` on desktop, translucent blur panel with navigation links (Library, Albums, Artists, Playlists, Settings).
- **Main View Area**: Fluid grid (12-column layout, `16px` gutters, `24px` container padding).
- **Persistent Player Bar**: Docked at bottom (`96px` height), heavy glass blur (`60px`), containing track info, scrubber progress bar, playback controls, Cyan visualizer bars, and volume slider.
- **Corner Radii**:
  - `8px` (`0.5rem`) for buttons, badges, inputs, table rows.
  - `16px` (`1rem`) for album art, large cards, modals.
  - `9999px` (Pill) for search bars, playback slider thumbs, and tag chips.

---

## 4. Key Stitch Screens Reference

The application interfaces designed in Stitch include:
1. **Discovery Dashboard** (`be716174e6e64256a5494692941d7d72`): Recommended tracks, recently added albums, featured playlists, and quick action banners.
2. **Music Library** (`e94bd31ec47541a786955da721e38562`): Grid & list views of albums, sorting, search filter pills, and track counts.
3. **Album Detail View** (`16fdb0ab45184404973fb5358e77817c`): Hero album cover with ambient glow, release metadata, hi-res badge, tracklist table with duration & track number, and play/shuffle actions.
4. **Now Playing - Full Screen** (`68f09dcbeb0644ebaeb7902c9ad64261`): Immersive distraction-free screen with large rotating/ambient album artwork, live synchronized lyrics, real-time waveform visualizer, and minimal studio overlay controls.
5. **Now Playing Dock & Dark Theme** (`6cc8418e052547c596c441dca8be93ec`, `480ded4658404cfebe93fdfa8fdcb0ab`).

---

## 5. Development & Contribution Guidelines

### 5.1. Directory Structure

```
.
├── .agent/              # OpenSpec skills and workflows
├── bin/                 # Compiled binaries
├── build/               # Platform packaging configs (macOS plist, Windows manifest, Linux desktop)
├── frontend/            # React + TypeScript + Vite application
│   ├── bindings/        # Auto-generated Wails service bindings
│   ├── src/             # Frontend source code (components, hooks, styles)
│   ├── package.json     # Frontend dependencies
│   └── vite.config.ts   # Vite configuration
├── openspec/            # OpenSpec specifications and changes
├── greetservice.go      # Sample Go backend service
├── main.go              # Wails application entry point & window configuration
├── go.mod               # Go module dependencies
├── Taskfile.yml         # Task runner configuration
└── README.md            # User-facing README
```

### 5.2. Common Commands

Run tasks using [`task`](https://taskfile.dev/) or direct `wails3` CLI:

- **Start Development Mode** (Hot reloading for frontend & Go backend):
  ```bash
  task dev
  # or: wails3 dev
  ```
- **Build Frontend Only**:
  ```bash
  cd frontend && npm run build
  ```
- **Build Desktop Binary**:
  ```bash
  task build
  ```
- **Package for Release**:
  ```bash
  task package
  ```

### 5.3. Coding Conventions for Agents

1. **Go Backend**:
   - Keep backend services modular. Create dedicated service structs for `AudioService`, `LibraryService`, `ConfigService`, `PlaylistService`.
   - Register services in `main.go` using `application.NewService(&MyService{})`.
   - Use `application.RegisterEvent[T]("event_name")` in `init()` for type-safe frontend event binding generation.
   - Return clean Go `error` types that deserialize gracefully into JavaScript `Promise.reject`.

2. **Frontend Components**:
   - Write strongly typed React components (`.tsx`).
   - Import backend methods directly from `../bindings/...`.
   - Strictly adhere to the **Obsidian Studio** design tokens: avoid arbitrary inline colors or unsupported hex values; always reference CSS custom properties or token variables.
   - Use `Inter` for general UI text and `JetBrains Mono` for all numbers, metrics, formats, bitrates, and timestamps.
   - Ensure responsive window resizing behavior: content should reflow gracefully without layout thrashing.

3. **Audio Pipeline & Performance**:
   - Ensure playback state updates (current time, progress, audio buffer analysis) operate efficiently without triggering unnecessary full-tree React re-renders.
   - Visualizer frames should utilize `requestAnimationFrame` or WebGL / 2D Canvas where applicable.
