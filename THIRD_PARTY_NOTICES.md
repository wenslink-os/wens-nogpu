# Third-party notices

wens-nogpu has no third-party Go dependencies (standard library only) and
bundles no third-party binaries. The following are downloaded on demand by
`wens-nogpu cpurender install`, `upscale install` and `remote ... install` and `ai install` from pinned URLs and verified by SHA-256
before use; each remains under its own licence:

| Component | Version | Licence | Source |
|---|---|---|---|
| Mesa llvmpipe (OpenGL on CPU) | 26.2.4 | MIT | https://gitlab.freedesktop.org/mesa/mesa, Windows build from https://github.com/jakoch/rasterizers |
| Mesa lavapipe (Vulkan on CPU) | 26.2.4 | MIT | as above |
| DXVK (Direct3D 8-11 to Vulkan) | 3.2.1 | zlib | https://github.com/doitsujin/dxvk |
| Magpie (window upscaler, `wens-nogpu upscale install`) | 0.13.0 | GPL-3.0 | https://github.com/Blinue/Magpie (started as a separate program; not linked) |
| Sunshine (game-stream host, `remote host install`) | 2026.914.233613 | GPL-3.0 | https://github.com/LizardByte/Sunshine (separate program) |
| Moonlight Portable (game-stream client, `remote client install`) | 6.2.0 | GPL-3.0 | https://github.com/moonlight-stream/moonlight-qt (separate program) |
| llama.cpp Windows CPU x64 build (`ai install`) | b13581 | MIT (bundled libraries carry their own notices, e.g. LLVM OpenMP: Apache-2.0 with LLVM exceptions) | https://github.com/ggml-org/llama.cpp |

`wens-nogpu bench capture` runs **PresentMon** (Intel,
https://github.com/GameTechDev/PresentMon) from a path supplied by the user.
PresentMon is not distributed with this project.

The tray icon (`cmd/wens-nogpu-tray/wens-nogpu.ico`) was drawn for this
project; its letter "W" is rendered from the DejaVu Sans Bold font
(Bitstream Vera licence, https://dejavu-fonts.github.io/License.html).
