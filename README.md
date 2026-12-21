# wens-nogpu

Open-source toolkit by **WENSLink Private Limited** to get the most out of PCs
and laptops that have no dedicated GPU, little VRAM or no SSD.

> **Honest limit:** software cannot create a GPU, VRAM or an SSD. wens-nogpu
> measures what a machine has, uses it as well as possible, and (in later
> phases) can hand work to a real GPU elsewhere on the network. Every
> performance claim is backed by a published benchmark.

## Status: v0.7.0

| Command | What it does |
|---|---|
| `wens-nogpu profile` | Read-only hardware inventory: CPU ISA (AVX2/AVX-512/AVX-VNNI), hybrid P/E cores, each GPU classified as integrated/discrete/software/no-driver, dedicated VRAM, RAM, each disk's HDD/SSD media and bus, system-drive media, network link speed, and target machine classes T1-T4. |
| `wens-nogpu bench analyze FILE.csv` | Summarises a PresentMon capture: avg FPS, 1% and 0.1% lows, p50/p95/p99/max frame time, stutter count, average CPU/GPU busy time. |
| `wens-nogpu bench capture` | Runs PresentMon against a game for N seconds, then analyses it. |

### Phase 2: CPU-as-GPU and HDD booster

| Command | What it does |
|---|---|
| `wens-nogpu cpurender install` | Downloads Mesa llvmpipe (OpenGL), Mesa lavapipe (Vulkan) and DXVK (Direct3D 8-11 to Vulkan) from pinned GitHub release URLs, verifies each SHA-256, installs to `%LOCALAPPDATA%\wens-nogpu\runtimes`. |
| `wens-nogpu cpurender detect GAME.exe` | Reads the PE import table: x64/x86 and graphics API. |
| `wens-nogpu cpurender plan GAME.exe` | Dry run: which DLLs would be placed and which environment variables set. |
| `wens-nogpu cpurender launch GAME.exe` | Places the CPU renderer DLLs next to the game (originals backed up, manifest written), sets `VK_DRIVER_FILES`, `GALLIUM_DRIVER`, `LP_NUM_THREADS`, and starts the game. |
| `wens-nogpu cpurender restore GAME_FOLDER` | Exact undo using the manifest; files changed since placement (game updates) are never deleted. |
| `wens-nogpu storage info FOLDER` | Logical vs on-disk size (shows compression savings). |
| `wens-nogpu storage warm FOLDER` | Reads game files in path order into the Windows file cache before launch (HDD). Budget defaults to half of free RAM. |
| `wens-nogpu storage compact [--undo] FOLDER` | Reversible NTFS LZX compression with Windows' own `compact.exe`; fewer bytes to read from an HDD. |

Safety rules:

- System files are never modified; everything happens inside the game folder or through environment variables.
- Games with anti-cheat (EasyAntiCheat, BattlEye, Vanguard and others) are refused: replacing graphics DLLs can cause bans.
- Direct3D 12 and 32-bit games are not supported by the CPU renderer in this release.
- CPU rendering is slow. It makes games *run* without a GPU; it does not make them fast.
- Storage commands refuse drive roots, `%SystemRoot%` and `%ProgramData%`.

### Phase 3: iGPU Boost

| Command | What it does |
|---|---|
| `wens-nogpu igpu status` | Each GPU's driver version, date and age with update advice; current resolution; active and available power plans. Read-only. |
| `wens-nogpu igpu power --mode performance\|balanced` | Switches the Windows power plan with `powercfg`, remembering the previous one. `--restore` switches back. |
| `wens-nogpu igpu prefer --gpu power\|high\|auto\|default GAME.exe` | Sets the same per-app GPU preference as Settings > System > Display > Graphics (HKCU only, no admin). `default` removes it; without `--gpu` it shows the current value. |
| `wens-nogpu upscale install` | Downloads Magpie 0.13.0 (GPL-3.0, pinned URL + SHA-256). Run as a separate program, not linked. |
| `wens-nogpu upscale run` | Starts Magpie and prints the steps: game at low resolution in a window, then Alt+Shift+A (Magpie's default shortcut) to scale it to full screen with FSR. |

### Phase 4: Remote GPU

The game runs on a PC that has a GPU (host); the low-spec PC (client) only
decodes a video stream, so it gets real-GPU performance over the network.

| Command | Where | What it does |
|---|---|---|
| `wens-nogpu remote host install` / `run` / `status` | GPU PC | Downloads Sunshine (GPL-3.0, pinned + SHA-256), starts it, checks its ports and lists the PC's IPv4 addresses. |
| `wens-nogpu remote client install` / `run` | low-spec PC | Downloads and starts Moonlight Portable (GPL-3.0, pinned + SHA-256). |
| `wens-nogpu remote net serve` | GPU PC | Starts the wens-nogpu network test responder on TCP 47900. |
| `wens-nogpu remote net test HOST_IP` | low-spec PC | Measures latency, jitter and host-to-client throughput and suggests Moonlight resolution, FPS and bitrate (bitrate capped at 60% of measured throughput). |
| `wens-nogpu remote wake MAC` | low-spec PC | Sends a Wake-on-LAN packet to the GPU PC. |

Moonlight clients also exist for Android, iOS, TVs and other devices; those
can stream from the host but cannot run `remote net test`.

### Phase 5: AI and heavy compute on CPU

| Command | What it does |
|---|---|
| `wens-nogpu ai install` | Downloads the llama.cpp Windows CPU x64 build b13581 (MIT, pinned + SHA-256). |
| `wens-nogpu ai suggest` | From total RAM and CPU features, lists which model sizes and GGUF quantisations fit, with a recommended choice. Estimates: weights = parameters x bits-per-weight / 8, plus KV cache and runtime overhead for a 4k context. |
| `wens-nogpu ai bench --model FILE.gguf` | Runs llama-bench over several thread counts (spread around the performance cores on hybrid CPUs) and remembers the fastest for generation. |
| `wens-nogpu ai run --model FILE.gguf` | Starts llama-server on `http://127.0.0.1:8080` (browser chat UI) with the benchmarked thread count. |
| `wens-nogpu run -- PROGRAM ARGS` | Runs any program with GPUs hidden (`CUDA_VISIBLE_DEVICES=-1`) and OpenMP/MKL/OpenBLAS threads sized to the physical cores. |

Models are not downloaded by wens-nogpu: pick a GGUF file yourself and check its licence.

Machine classes (Master Plan v3.0):

| Class | Meaning |
|---|---|
| T1 | No discrete GPU, working integrated GPU |
| T2 | No usable GPU or driver |
| T3 | System drive on HDD |
| T4 | 8 GB RAM or less |

## Install (Windows 10/11, x64)

No administrator rights are needed. In PowerShell:

```powershell
irm https://github.com/wenslink-os/wens-nogpu/releases/latest/download/install.ps1 -OutFile install.ps1
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

The installer downloads the release zip, checks it against the release's
`SHA256SUMS.txt`, installs to `%LOCALAPPDATA%\Programs\wens-nogpu` and adds it
to your user PATH. Remove it with `.\install.ps1 -Uninstall`.

Prefer a manual install? Download `wens-nogpu-<version>-windows-x64.zip` from
[Releases](https://github.com/wenslink-os/wens-nogpu/releases), compare its
SHA-256 with `SHA256SUMS.txt` (`Get-FileHash file.zip`), and unzip it anywhere.

## Tray app

`wens-nogpu-tray.exe` puts a wens-nogpu icon in the notification area (next to
the clock; on Windows 11 it may sit behind the ^ arrow). The installer adds a
Start menu shortcut named **wens-nogpu**. Right-click (or left-click) the icon:

| Menu | What it runs |
|---|---|
| Status | `wens-nogpu profile`, shown as a short report |
| Power plan | `igpu power --mode performance` / `--mode balanced` / `--restore` |
| App GPU preference | asks for an .exe, then `igpu prefer --gpu power` / `high` / `default` |
| Remote host (Sunshine) | Start (`remote host run`), Stop, Check ports, Open Sunshine settings |
| AI server (llama.cpp) | Start with the last model, Choose model (.gguf), Stop, Open chat in browser (port 8080) |
| Start with Windows | adds or removes the tray in `HKCU\...\CurrentVersion\Run` |

The tray runs `wens-nogpu.exe` for every action, so it behaves exactly like the
command line. Sunshine and the AI server started from the tray are kept in
Windows job objects: **Stop** ends only those processes, never ones you started
elsewhere. On **Exit** you choose whether they keep running. Logs of processes
started from the tray are in `%LOCALAPPDATA%\wens-nogpu\state\tray-*.log`.
Install Sunshine and llama.cpp first (`wens-nogpu remote host install`,
`wens-nogpu ai install`); the tray does not download anything.

`wens-nogpu-tray.exe --selftest [--model FILE.gguf]` runs every tray action
without clicks (menu, icon, status, power plan change and restore, Sunshine and
AI server start/stop through job objects, startup entry) and writes a PASS/FAIL
report to `%TEMP%\wens-nogpu-tray-selftest.txt`. It puts back everything it changes.

## Measured results

One machine, measured by the maintainers on 21-22 December 2026: MSI Katana 15
(Intel Core i9-13900H, 16 GB RAM, Intel Iris Xe + NVIDIA RTX 4060 Laptop, NVMe SSD),
Windows 11. Test programs are in `tools/`. These numbers show that each lane
works; they are not a prediction for other hardware.

| Test | Setup | Result |
|---|---|---|
| OpenGL demo, 20,000 triangles | Intel Iris Xe (normal) | 449 FPS |
| OpenGL demo, 20,000 triangles | `cpurender launch` (Mesa llvmpipe, CPU only) | 81 FPS, renderer reported as llvmpipe |
| Direct3D 11 demo, 200,000 triangles | Intel Iris Xe (normal) | 143 FPS |
| Direct3D 11 demo, 200,000 triangles | `igpu prefer --gpu high` (RTX 4060) | 3,155 FPS |
| Direct3D 11 demo, 20,000 triangles | `cpurender launch` (DXVK on lavapipe, CPU only) | 458 FPS, adapter reported as llvmpipe |
| LZX compression, 56 MB of DLLs | `storage compact` | 19.5 MB on disk (65% less to read) |
| Qwen2.5 0.5B Q4_K_M | `ai bench` (llama.cpp CPU) | 133 tokens/s generation at 14 threads |
| Desktop stream to an Android phone | `remote host` + Moonlight over Wi-Fi | working; latency not measured |

Not yet measured: load-time gains on a real HDD, Vulkan-only apps on lavapipe,
FPS gain from Magpie upscaling, and latency/FPS of remote streaming.

## Build

Requires Go 1.22+. No third-party modules.

```powershell
go test ./...
go build -trimpath -ldflags "-s -w" -o dist\wens-nogpu.exe .\cmd\wens-nogpu
```

## Usage

```powershell
.\dist\wens-nogpu.exe profile --out profiles\my-pc.json

# Frame-time benchmark (PresentMon console app downloaded separately;
# run from an Administrator terminal)
.\dist\wens-nogpu.exe bench capture --presentmon C:\Tools\PresentMon.exe --process game.exe --seconds 60 --delay 10 --out results\game.json

# --delay (default 10 s) gives time to bring the game to the foreground.
# Browsers stop rendering while their window is covered.

# Analyse an existing capture
.\dist\wens-nogpu.exe bench analyze --app game.exe captures\game.csv
```

### Benchmark definitions

- **Avg FPS** = frames / total frame time
- **1% / 0.1% low** = 1000 / mean of the slowest 1% / 0.1% frame times
- **Pxx** = nearest-rank percentile of `MsBetweenPresents`
- **Stutter** = a frame longer than 2x the median frame time

## Roadmap

1. Profiler + benchmark harness
2. CPU-as-GPU launcher (Mesa llvmpipe / lavapipe / DXVK) + HDD booster
3. iGPU boost: driver health, power plan, GPU preference, upscaling
4. Remote GPU: Sunshine/Moonlight, network test, Wake-on-LAN (GPU-over-IP later)
5. AI/heavy compute on CPU: llama.cpp install, model advice, thread benchmark, CPU-only runner
6. Installer, GitHub release with checksums, measured results, tray app (this release)

## License

Apache-2.0. See `LICENSE` and `THIRD_PARTY_NOTICES.md`.

## Test program: wens-gldemo

`tools/gldemo/gldemo.c` is a small OpenGL load generator for machines without
games. It draws shaded triangles for a fixed time, shows FPS and the active
OpenGL renderer in its title bar, and writes `wens-gldemo-result.txt` next to
the executable.

```powershell
# build (Linux/WSL with mingw-w64)
x86_64-w64-mingw32-gcc -O2 -Wall -Wextra -mwindows tools/gldemo/gldemo.c -lopengl32 -lgdi32 -o tools/gldemo/wens-gldemo.exe

# usage: wens-gldemo.exe [seconds=20] [triangles=20000]
```

## Test program: wens-d3d11demo

`tools/d3d11demo/d3d11demo.c` is the Direct3D 11 counterpart (tests DXVK on
lavapipe). Triangles are generated in the vertex shader; shaders are compiled
at runtime with Windows' `d3dcompiler_47.dll`. Result file:
`wens-d3d11demo-result.txt`, including the adapter name DXGI reports.

```powershell
x86_64-w64-mingw32-gcc -O2 -s -Wall -Wextra -mwindows tools/d3d11demo/d3d11demo.c -ld3d11 -ldxgi -luuid -o tools/d3d11demo/wens-d3d11demo.exe
# usage: wens-d3d11demo.exe [seconds=20] [triangles=200000] [width=1280] [height=720]
```
