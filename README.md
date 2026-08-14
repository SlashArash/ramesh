# Ramesh — Universal Desktop Music Player

<div align="center">

**A modern, high-fidelity cross-platform desktop music player designed for audiophiles and power users.**

[![Built with Wails](https://img.shields.io/badge/Built%20with-Wails%20v3-00ADD8?style=flat-square&logo=go)](https://v3.wails.io/)
[![React](https://img.shields.io/badge/Frontend-React%2018%20%2B%20TypeScript-61DAFB?style=flat-square&logo=react)](https://react.dev/)
[![Platforms](https://img.shields.io/badge/Platforms-macOS%20%7C%20Windows%20%7C%20Linux-blue?style=flat-square)]()


</div>

---

## 🌟 Overview

**Ramesh** is a desktop music player combining the performance, native desktop integration, and memory efficiency of **Go (Wails v3)** with a fluid, reactive **React + TypeScript** interface. 

Ramesh provides an immersive glassmorphic aesthetic with dark obsidian tones, vibrant electric violet and cyan accents, and real-time audio visualization.

---

## ✨ Features

- **🎧 Audiophile-Grade Playback**: Support for bit-perfect audio formats including FLAC, ALAC, WAV, AAC, MP3, and OGG with high-resolution metadata inspection (sample rates, bit depths, and bitrates).
- **📚 Library & Album Management**: Instant local directory scanning, tag extraction (ID3v2, Vorbis, MP4), playlist creation, and multi-criteria search.
- **🌌 Immersive Now Playing & Fullscreen Mode**: Distraction-free playback experience with live audio visualizer waveforms, synchronized lyrics, and dynamic color adaptation.
- **🖥️ Native Desktop Integration**:
  - **macOS**: Translucent vibrancy backdrops (`MacBackdropTranslucent`), traffic light inset controls, and native media keys.
  - **Windows**: Acrylic/Mica support and taskbar media controls.
  - **Linux**: Wayland and X11 native desktop compliance with lightweight WebKitGTK.

---

## 🎨 Design System

The visual language is defined in the [Obsidian Studio Stitch Project](https://stitch.withgoogle.com/projects/17794349753785080505?pli=1):

- **Palette**:
  - **Base / Surface**: Obsidian (`#0b1326`, `#020617`, `#171f33`)
  - **Primary Accent**: Electric Violet (`#8b5cf6` / `#d0bcff`) — active playback states, progress tracks, and primary actions
  - **Secondary Accent**: Cyan (`#06b6d4` / `#4cd7f6`) — visualizer bars, volume indicators, and Hi-Fi badges
- **Typography**:
  - **UI**: [Inter](https://fonts.google.com/specimen/Inter) for clean, readable interface copy.
  - **Technical Metadata**: [JetBrains Mono](https://fonts.google.com/specimen/JetBrains+Mono) for track times, bitrates, sample rates, and audio codecs.
- **Layout Model**: Fixed 260px translucent sidebar + fluid 12-column content grid + 96px docked glass player bar.


---

## 🛠️ Architecture & Tech Stack

```
├── Backend: Go 1.21+ & Wails v3
│   ├── Native window management & OS system calls
│   ├── Audio decoding engine & stream buffer management
│   └── Local SQLite database & file metadata scanner
└── Frontend: React 18 + TypeScript + Vite
    ├── Obsidian Studio Design System (CSS Modules / Variables)
    ├── Real-time canvas visualizers & playback scrubber
    └── Wails v3 Typed Service Bindings & Event System
```

---

## 🚀 Getting Started

### Prerequisites

- [Go](https://golang.org/dl/) (version 1.21 or later)
- [Node.js](https://nodejs.org/) (version 18 or later) & npm
- [Wails v3 CLI](https://v3.wails.io/getting-started/installation/) (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`)
- [Task](https://taskfile.dev/#/installation) (recommended task runner)

### Running in Development

To start the application in development mode with hot-reloading for both Go backend code and React frontend:

```bash
# Using Taskfile (recommended)
task dev

# Or directly with Wails 3 CLI
wails3 dev
```

### Building for Production

Build platform-specific executables in the `bin/` directory:

```bash
# Build binary for current host OS
task build

# Package production installer / bundle (.app, .exe, .deb/rpm)
task package
```

### Frontend Standalone

To run or build the frontend independently:

```bash
cd frontend
npm install
npm run dev      # Start Vite dev server on http://localhost:9245
npm run build    # Type-check and compile frontend bundle to frontend/dist
```

---

## 📁 Project Structure

```
.
├── .agent/              # OpenSpec skills and workflows
├── bin/                 # Compiled binary outputs
├── build/               # OS-specific packaging configurations (macOS, Windows, Linux)
├── frontend/            # React + TypeScript Vite frontend
│   ├── bindings/        # Auto-generated Wails Go bindings
│   ├── public/          # Static assets (icons, fonts)
│   ├── src/             # UI components, pages, hooks, styles
│   └── package.json     # Frontend dependencies & scripts
├── openspec/            # OpenSpec specifications and tracking
├── greetservice.go      # Sample backend service
├── main.go              # Application entry point & Wails window setup
├── Taskfile.yml         # Cross-platform build & run tasks
├── AGENTS.md            # AI Agent architecture and design guide
└── README.md            # Project documentation
```

---

## 🤝 Contributing

Contributions are welcome! Please ensure:
1. All UI additions strictly adhere to the [Obsidian Studio Design Tokens](file:///Users/arash/Projects/ramesh/AGENTS.md).
2. Code follows Go and TypeScript standards.
3. For AI agents and automated tools, consult [AGENTS.md](file:///Users/arash/Projects/ramesh/AGENTS.md) before implementing changes.

---

## 📄 License

This project is licensed under the MIT License.
