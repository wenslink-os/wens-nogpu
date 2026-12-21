package cpurender

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestClassifyImports(t *testing.T) {
	cases := []struct {
		in   []string
		want API
	}{
		{[]string{"KERNEL32.dll", "d3d11.dll", "DXGI.dll"}, APID3D11},
		{[]string{"d3d9.dll"}, APID3D9},
		{[]string{"OPENGL32.dll", "user32.dll"}, APIOpenGL},
		{[]string{"vulkan-1.dll"}, APIVulkan},
		{[]string{"d3d12.dll", "dxgi.dll"}, APID3D12},
		{[]string{"kernel32.dll"}, APIUnknown},
	}
	for _, c := range cases {
		if got, _ := ClassifyImports(c.in); got != c.want {
			t.Errorf("%v: got %s want %s", c.in, got, c.want)
		}
	}
}

func TestInspectSelf(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("needs a PE file")
	}
	exe, _ := os.Executable()
	e, err := Inspect(exe)
	if err != nil || e.Arch != "x64" {
		t.Fatalf("%+v %v", e, err)
	}
}

// testdata/gldemo.exe is tools/gldemo built with mingw-w64; it imports OPENGL32.dll.
func TestInspectRealPE(t *testing.T) {
	e, err := Inspect("testdata/gldemo.exe")
	if err != nil {
		t.Fatal(err)
	}
	if e.Arch != "x64" || e.Detected != APIOpenGL || !reflect.DeepEqual(e.Imports, []string{"opengl32.dll"}) {
		t.Fatalf("%+v", e)
	}
}

func TestInspectRejectsNonPE(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(p, []byte("not a pe"), 0o644)
	if _, err := Inspect(p); err == nil {
		t.Fatal("expected error")
	}
}

func TestFindAntiCheat(t *testing.T) {
	dir := t.TempDir()
	if hit, err := FindAntiCheat(dir); err != nil || hit != "" {
		t.Fatalf("clean dir: %q %v", hit, err)
	}
	os.MkdirAll(filepath.Join(dir, "bin", "EasyAntiCheat"), 0o755)
	if hit, _ := FindAntiCheat(dir); !strings.Contains(hit, "EasyAntiCheat") {
		t.Fatalf("missed EAC: %q", hit)
	}
	dir2 := t.TempDir()
	os.WriteFile(filepath.Join(dir2, "BEService_x64.exe"), nil, 0o644)
	os.MkdirAll(filepath.Join(dir2, "BattlEye"), 0o755)
	if hit, _ := FindAntiCheat(dir2); hit == "" {
		t.Fatal("missed BattlEye")
	}
}

func TestPlaceAndRestore(t *testing.T) {
	game := t.TempDir()
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "opengl32.dll"), []byte("MESA"), 0o644)
	os.WriteFile(filepath.Join(src, "libgallium_wgl.dll"), []byte("GALLIUM"), 0o644)
	// the game ships its own opengl32.dll, which must be backed up
	os.WriteFile(filepath.Join(game, "opengl32.dll"), []byte("ORIGINAL"), 0o644)
	files := map[string]string{
		"opengl32.dll":       filepath.Join(src, "opengl32.dll"),
		"libgallium_wgl.dll": filepath.Join(src, "libgallium_wgl.dll"),
	}
	m, err := Place(game, APIOpenGL, files, "test")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(game, "opengl32.dll")); string(b) != "MESA" {
		t.Fatalf("placed content %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(game, "opengl32.dll"+backupSuffix)); string(b) != "ORIGINAL" {
		t.Fatalf("backup content %q", b)
	}
	if len(m.Files) != 2 {
		t.Fatalf("manifest %+v", m)
	}
	// placing again for the same API is idempotent
	if _, err := Place(game, APIOpenGL, files, "test"); err != nil {
		t.Fatalf("idempotent place: %v", err)
	}
	// a different API must be refused until restore
	if _, err := Place(game, APID3D11, files, "test"); err == nil {
		t.Fatal("conflicting place accepted")
	}
	if _, err := Restore(game); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(game)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !reflect.DeepEqual(names, []string{"opengl32.dll"}) {
		t.Fatalf("after restore: %v", names)
	}
	if b, _ := os.ReadFile(filepath.Join(game, "opengl32.dll")); string(b) != "ORIGINAL" {
		t.Fatalf("restored content %q", b)
	}
}

func TestRestoreKeepsChangedFiles(t *testing.T) {
	game, src := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "d3d11.dll"), []byte("DXVK"), 0o644)
	if _, err := Place(game, APID3D11, map[string]string{"d3d11.dll": filepath.Join(src, "d3d11.dll")}, "t"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(game, "d3d11.dll"), []byte("GAME-UPDATE"), 0o644)
	if _, err := Restore(game); err == nil || !strings.Contains(err.Error(), "changed since placement") {
		t.Fatalf("expected changed-file error, got %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(game, "d3d11.dll")); string(b) != "GAME-UPDATE" {
		t.Fatal("updated file was deleted")
	}
}

func TestPlaceRollsBackOnError(t *testing.T) {
	game := t.TempDir()
	os.WriteFile(filepath.Join(game, "dxgi.dll"), []byte("ORIG"), 0o644)
	_, err := Place(game, APID3D11, map[string]string{"dxgi.dll": filepath.Join(t.TempDir(), "missing.dll")}, "t")
	if err == nil {
		t.Fatal("expected error")
	}
	if b, _ := os.ReadFile(filepath.Join(game, "dxgi.dll")); string(b) != "ORIG" {
		t.Fatalf("original not restored: %q", b)
	}
	if m, _ := ReadManifest(game); m != nil {
		t.Fatal("manifest left after failed place")
	}
}

func TestMergeEnv(t *testing.T) {
	got := MergeEnv([]string{"PATH=x", "vk_driver_files=old", "A=1"}, map[string]string{"VK_DRIVER_FILES": "new", "LP_NUM_THREADS": "8"})
	want := []string{"PATH=x", "A=1", "LP_NUM_THREADS=8", "VK_DRIVER_FILES=new"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestBuildPlanNeedsRuntimes(t *testing.T) {
	exe := Executable{Path: filepath.Join(t.TempDir(), "g.exe"), Arch: "x64"}
	if _, err := BuildPlan(t.TempDir(), exe, APIOpenGL, 4); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("got %v", err)
	}
	if _, err := BuildPlan(t.TempDir(), exe, APID3D12, 4); err == nil {
		t.Fatal("d3d12 accepted")
	}
	exe.Arch = "x86"
	if _, err := BuildPlan(t.TempDir(), exe, APIVulkan, 4); err == nil || !strings.Contains(err.Error(), "x64 only") {
		t.Fatalf("got %v", err)
	}
}
