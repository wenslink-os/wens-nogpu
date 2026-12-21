// Package cpurender runs graphics applications on CPU renderers (Mesa
// llvmpipe for OpenGL, Mesa lavapipe for Vulkan, DXVK on lavapipe for
// Direct3D 8-11) without changing any system files.
package cpurender

import (
	"debug/pe"
	"fmt"
	"strings"
)

// API is a graphics API family.
type API string

const (
	APIOpenGL  API = "gl"
	APIVulkan  API = "vk"
	APID3D8    API = "d3d8"
	APID3D9    API = "d3d9"
	APID3D10   API = "d3d10"
	APID3D11   API = "d3d11"
	APID3D12   API = "d3d12"
	APIUnknown API = "unknown"
)

// ParseAPI validates a user-supplied --api value.
func ParseAPI(s string) (API, error) {
	switch a := API(strings.ToLower(s)); a {
	case APIOpenGL, APIVulkan, APID3D8, APID3D9, APID3D10, APID3D11, APID3D12:
		return a, nil
	}
	return "", fmt.Errorf("unknown api %q (use gl, vk, d3d8, d3d9, d3d10, d3d11)", s)
}

// Executable describes a PE file's architecture and graphics imports.
type Executable struct {
	Path     string   `json:"path"`
	Arch     string   `json:"arch"` // x64 | x86 | arm64 | unknown
	Imports  []string `json:"graphics_imports"`
	Detected API      `json:"detected_api"`
	Note     string   `json:"note"`
}

var importAPI = []struct {
	dll string
	api API
}{
	// Most specific first: a D3D11 game usually also imports dxgi.dll.
	{"d3d12.dll", APID3D12},
	{"d3d11.dll", APID3D11},
	{"d3d10_1.dll", APID3D10},
	{"d3d10.dll", APID3D10},
	{"d3d9.dll", APID3D9},
	{"d3d8.dll", APID3D8},
	{"vulkan-1.dll", APIVulkan},
	{"opengl32.dll", APIOpenGL},
}

// ClassifyImports picks the graphics API from a list of imported DLL names.
func ClassifyImports(imports []string) (API, []string) {
	have := map[string]bool{}
	var gfx []string
	for _, imp := range imports {
		l := strings.ToLower(strings.TrimSpace(imp))
		if i := strings.Index(l, ":"); i >= 0 { // debug/pe returns "func:dll" for symbols
			l = l[i+1:]
		}
		have[l] = true
	}
	for _, e := range importAPI {
		if have[e.dll] {
			gfx = append(gfx, e.dll)
		}
	}
	if have["dxgi.dll"] {
		gfx = append(gfx, "dxgi.dll")
	}
	for _, e := range importAPI {
		if have[e.dll] {
			return e.api, gfx
		}
	}
	return APIUnknown, gfx
}

// Inspect reads the PE header and import table of exe.
func Inspect(exe string) (Executable, error) {
	f, err := pe.Open(exe)
	if err != nil {
		return Executable{}, fmt.Errorf("%s is not a readable Windows executable: %w", exe, err)
	}
	defer f.Close()
	out := Executable{Path: exe, Imports: []string{}}
	switch f.Machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		out.Arch = "x64"
	case pe.IMAGE_FILE_MACHINE_I386:
		out.Arch = "x86"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		out.Arch = "arm64"
	default:
		out.Arch = "unknown"
	}
	// debug/pe's ImportedLibraries is not implemented for PE files (it always
	// returns nil), so the DLL names are taken from the imported symbols,
	// which are reported as "Function:DLL".
	syms, err := f.ImportedSymbols()
	if err != nil {
		return out, fmt.Errorf("read imports: %w", err)
	}
	seen := map[string]bool{}
	var libs []string
	for _, s := range syms {
		i := strings.LastIndexByte(s, ':')
		if i < 0 {
			continue
		}
		if dll := strings.ToLower(s[i+1:]); !seen[dll] {
			seen[dll] = true
			libs = append(libs, dll)
		}
	}
	out.Detected, out.Imports = ClassifyImports(libs)
	if out.Imports == nil {
		out.Imports = []string{}
	}
	if out.Detected == APIUnknown {
		out.Note = "no graphics DLL in the static import table; the app may load it at runtime (common for Unity/Unreal launchers). Pass --api explicitly."
	}
	return out, nil
}
