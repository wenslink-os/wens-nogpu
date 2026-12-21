package cpurender

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/wenslink-os/wens-nogpu/internal/runtimes"
)

// Plan is what has to happen to run one executable on the CPU.
type Plan struct {
	API      API               `json:"api"`
	Arch     string            `json:"arch"`
	GameDir  string            `json:"game_dir"`
	Files    map[string]string `json:"files"` // name in game dir -> source path
	Env      map[string]string `json:"env"`
	Backends []string          `json:"backends"`
	Notes    []string          `json:"notes"`
}

// BuildPlan maps an API to runtime files and environment variables.
// threads <= 0 uses all logical CPUs.
func BuildPlan(root string, exe Executable, api API, threads int) (*Plan, error) {
	if threads <= 0 {
		threads = runtime.NumCPU()
	}
	p := &Plan{API: api, Arch: exe.Arch, GameDir: filepath.Dir(exe.Path),
		Files: map[string]string{}, Env: map[string]string{}, Notes: []string{}}
	dirOf := func(name string) string {
		a, _ := runtimes.Find(name)
		return runtimes.Dir(root, a)
	}
	need := func(name string) error {
		a, _ := runtimes.Find(name)
		if !runtimes.Installed(root, a) {
			return fmt.Errorf("%s is not installed: run 'wens-nogpu cpurender install'", name)
		}
		return nil
	}
	lavapipe := func() error {
		if exe.Arch != "x64" {
			return fmt.Errorf("lavapipe runtime is x64 only; %s is %s", filepath.Base(exe.Path), exe.Arch)
		}
		if err := need("lavapipe"); err != nil {
			return err
		}
		icd, err := runtimes.LavapipeICD(root)
		if err != nil {
			return err
		}
		p.Env["VK_DRIVER_FILES"] = icd  // Vulkan loader 1.3.234+
		p.Env["VK_ICD_FILENAMES"] = icd // older loaders
		p.Env["LP_NUM_THREADS"] = strconv.Itoa(threads)
		p.Backends = append(p.Backends, "lavapipe")
		return nil
	}

	switch api {
	case APIOpenGL:
		if exe.Arch != "x64" {
			return nil, fmt.Errorf("llvmpipe runtime is x64 only; %s is %s", filepath.Base(exe.Path), exe.Arch)
		}
		if err := need("llvmpipe"); err != nil {
			return nil, err
		}
		d := filepath.Join(dirOf("llvmpipe"), "x64")
		p.Files["opengl32.dll"] = filepath.Join(d, "opengl32.dll")
		p.Files["libgallium_wgl.dll"] = filepath.Join(d, "libgallium_wgl.dll")
		p.Env["GALLIUM_DRIVER"] = "llvmpipe"
		p.Env["LP_NUM_THREADS"] = strconv.Itoa(threads)
		p.Backends = append(p.Backends, "llvmpipe")
		p.Notes = append(p.Notes, "opengl32.dll placed next to the game takes priority over the system OpenGL driver")
	case APIVulkan:
		if err := lavapipe(); err != nil {
			return nil, err
		}
		p.Notes = append(p.Notes, "no files are copied: the Vulkan loader is pointed at lavapipe through environment variables, so launch through wens-nogpu")
	case APID3D8, APID3D9, APID3D10, APID3D11:
		if err := lavapipe(); err != nil {
			return nil, err
		}
		if err := need("dxvk"); err != nil {
			return nil, err
		}
		d := filepath.Join(dirOf("dxvk"), "x64")
		names := map[API][]string{
			APID3D8:  {"d3d8.dll", "d3d9.dll"},
			APID3D9:  {"d3d9.dll"},
			APID3D10: {"d3d10core.dll", "d3d11.dll", "dxgi.dll"},
			APID3D11: {"d3d11.dll", "dxgi.dll"},
		}[api]
		for _, n := range names {
			p.Files[n] = filepath.Join(d, n)
		}
		p.Backends = append(p.Backends, "dxvk")
		p.Notes = append(p.Notes, "DXVK translates Direct3D to Vulkan; Vulkan runs on lavapipe only when launched through wens-nogpu (on a PC with a GPU, a launch from Steam would use the real GPU)")
	case APID3D12:
		return nil, fmt.Errorf("Direct3D 12 on CPU is not supported in this release: Windows WARP is used only if the game itself offers a software adapter")
	default:
		return nil, fmt.Errorf("graphics API unknown: pass --api gl|vk|d3d8|d3d9|d3d10|d3d11")
	}
	return p, nil
}
