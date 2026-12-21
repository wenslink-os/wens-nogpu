// Package runtimes downloads, verifies and unpacks the third-party CPU
// graphics runtimes used by the CPU-as-GPU lane (Master Plan v3.0, Lane B).
package runtimes

// Artifact is one pinned upstream release file.
type Artifact struct {
	Group   string            // cpurender | upscale
	Name    string            // runtime name: llvmpipe | lavapipe | dxvk | magpie
	Version string            // upstream version
	URL     string            // official GitHub release asset
	SHA256  string            // digest published by GitHub for the asset
	Format  string            // zip | tar.gz
	Files   map[string]string // archive path -> destination path (relative to runtime dir)
	// ExtractAll unpacks every regular file under StripPrefix, keeping the
	// relative layout; Files is then ignored.
	ExtractAll  bool
	StripPrefix string
	License     string
	Source      string
}

// Catalog pins every artifact by URL and SHA-256. Digests were taken from the
// GitHub release API on 2026-12-21 and re-checked by downloading each file.
var Catalog = []Artifact{
	{
		Group:   "cpurender",
		Name:    "llvmpipe",
		Version: "26.2.4",
		URL:     "https://github.com/jakoch/rasterizers/releases/download/20261006/llvmpipe-x64-26.2.4.zip",
		SHA256:  "64ae25ceb73beaa09b7fdfab9fc18c37ecc7ea70465786d49be87396e5abb924",
		Format:  "zip",
		Files: map[string]string{
			"bin/opengl32.dll":       "x64/opengl32.dll",
			"bin/libgallium_wgl.dll": "x64/libgallium_wgl.dll",
		},
		License: "MIT (Mesa 3D)",
		Source:  "https://github.com/jakoch/rasterizers (prebuilt Mesa llvmpipe for Windows)",
	},
	{
		Group:   "cpurender",
		Name:    "lavapipe",
		Version: "26.2.4",
		URL:     "https://github.com/jakoch/rasterizers/releases/download/20261006/lavapipe-x64-26.2.4.zip",
		SHA256:  "dd6d69c0df698bacf6633711912e8eb1cf6e70b2796d46240c7ee3708e27a438",
		Format:  "zip",
		Files: map[string]string{
			"bin/vulkan_lvp.dll": "x64/vulkan_lvp.dll",
		},
		License: "MIT (Mesa 3D)",
		Source:  "https://github.com/jakoch/rasterizers (prebuilt Mesa lavapipe for Windows)",
	},
	{
		Group:   "cpurender",
		Name:    "dxvk",
		Version: "3.2.1",
		URL:     "https://github.com/doitsujin/dxvk/releases/download/v3.2.1/dxvk-3.2.1.tar.gz",
		SHA256:  "18798917339c189a6b310f7f72a52fb85bbffc3b2c947b7934b5d271e522405c",
		Format:  "tar.gz",
		Files: map[string]string{
			"dxvk-3.2.1/x64/d3d8.dll":      "x64/d3d8.dll",
			"dxvk-3.2.1/x64/d3d9.dll":      "x64/d3d9.dll",
			"dxvk-3.2.1/x64/d3d10core.dll": "x64/d3d10core.dll",
			"dxvk-3.2.1/x64/d3d11.dll":     "x64/d3d11.dll",
			"dxvk-3.2.1/x64/dxgi.dll":      "x64/dxgi.dll",
			"dxvk-3.2.1/x32/d3d8.dll":      "x32/d3d8.dll",
			"dxvk-3.2.1/x32/d3d9.dll":      "x32/d3d9.dll",
			"dxvk-3.2.1/x32/d3d10core.dll": "x32/d3d10core.dll",
			"dxvk-3.2.1/x32/d3d11.dll":     "x32/d3d11.dll",
			"dxvk-3.2.1/x32/dxgi.dll":      "x32/dxgi.dll",
		},
		License: "zlib",
		Source:  "https://github.com/doitsujin/dxvk",
	},
	{
		Group:      "upscale",
		Name:       "magpie",
		Version:    "0.13.0",
		URL:        "https://github.com/Blinue/Magpie/releases/download/v0.13.0/Magpie-v0.13.0-x64.zip",
		SHA256:     "a3f774dce9d2e050fb0934c362d51d8db459a2e79e6f937bdb86852312899a9e",
		Format:     "zip",
		ExtractAll: true,
		License:    "GPL-3.0 (run as a separate program, not linked)",
		Source:     "https://github.com/Blinue/Magpie",
	},
	{
		Group:       "remote",
		Name:        "sunshine",
		Version:     "2026.914.233613",
		URL:         "https://github.com/LizardByte/Sunshine/releases/download/v2026.914.233613/Sunshine-Windows-AMD64-lite.zip",
		SHA256:      "233008e46f4c0e501a586cbfd6c4fd4a4c0d414a0b5fc7f13c070eb92ec3824b",
		Format:      "zip",
		ExtractAll:  true,
		StripPrefix: "Sunshine/",
		License:     "GPL-3.0 (run as a separate program, not linked)",
		Source:      "https://github.com/LizardByte/Sunshine",
	},
	{
		Group:      "remote",
		Name:       "moonlight",
		Version:    "6.2.0",
		URL:        "https://github.com/moonlight-stream/moonlight-qt/releases/download/v6.2.0/MoonlightPortable-x64-6.2.0.zip",
		SHA256:     "6f91d268b41ed5ca8066d9d7578dc403b8db190991ff48f00b1700465f8f7ebf",
		Format:     "zip",
		ExtractAll: true,
		License:    "GPL-3.0 (run as a separate program, not linked)",
		Source:     "https://github.com/moonlight-stream/moonlight-qt",
	},
	{
		Group:      "ai",
		Name:       "llamacpp",
		Version:    "b13581",
		URL:        "https://github.com/ggml-org/llama.cpp/releases/download/b13581/llama-b13581-bin-win-cpu-x64.zip",
		SHA256:     "9760b160c061e02bb024f2d64de00a08dd5cd449654b4a831f13d350be3703a4",
		Format:     "zip",
		ExtractAll: true,
		License:    "MIT (llama.cpp / ggml)",
		Source:     "https://github.com/ggml-org/llama.cpp (Windows CPU x64 build)",
	},
}

// Group returns the catalog entries of one group.
func GroupOf(group string) []Artifact {
	var out []Artifact
	for _, a := range Catalog {
		if a.Group == group {
			out = append(out, a)
		}
	}
	return out
}

// Find returns the catalog entry for name.
func Find(name string) (Artifact, bool) {
	for _, a := range Catalog {
		if a.Name == name {
			return a, true
		}
	}
	return Artifact{}, false
}
