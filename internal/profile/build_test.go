package profile

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/cpuinfo"
)

var fixedNow = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

func load(t *testing.T, name string, cpu cpuinfo.Info) *Profile {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(raw, cpu, fixedNow, "wens-nogpu test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildMSIKatana(t *testing.T) {
	cpu := cpuinfo.Info{Supported: true, Vendor: "GenuineIntel", Brand: "13th Gen Intel(R) Core(TM) i9-13900H", ISA: []string{"SSE2", "AVX", "AVX2", "AVX-VNNI"}, Hybrid: true}
	p := load(t, "msi_katana.json", cpu)

	if p.CPU.CoresPhysical != 14 || p.CPU.Threads != 20 || !p.CPU.Hybrid {
		t.Fatalf("cpu: %+v", p.CPU)
	}
	if len(p.GPUs) != 2 {
		t.Fatalf("gpus: %d", len(p.GPUs))
	}
	if g := p.GPUs[0]; g.Type != "integrated" || g.Vendor != "Intel" || g.DedicatedMB != 128 {
		t.Fatalf("igpu: %+v", g)
	}
	if g := p.GPUs[1]; g.Type != "discrete" || g.Vendor != "NVIDIA" || g.DedicatedMB != 8188 || g.DedicatedMBSource != "registry_qwMemorySize" {
		t.Fatalf("dgpu: %+v", g)
	}
	if p.Memory.TotalMB != 16076 || p.Memory.AvailableMB != 2284 {
		t.Fatalf("memory: %+v", p.Memory)
	}
	if p.SystemDriveMedia != "SSD" || !p.Summary.HDDPresent {
		t.Fatalf("disks: sys=%s summary=%+v", p.SystemDriveMedia, p.Summary)
	}
	if !reflect.DeepEqual(p.Disks[0].DriveLetters, []string{"C:", "D:"}) || p.Disks[1].Bus != "USB" {
		t.Fatalf("disk mapping: %+v", p.Disks)
	}
	if len(p.Network) != 1 || p.Network[0].RxLinkMbps != 866 {
		t.Fatalf("network: %+v", p.Network)
	}
	if len(p.Classes) != 0 {
		t.Fatalf("a machine with RTX 4060 + NVMe + 16GB must have no target class, got %v", p.Classes)
	}
	if !p.System.HasBattery || p.CollectedAt != "2026-12-21T18:00:00Z" {
		t.Fatalf("system: %+v %s", p.System, p.CollectedAt)
	}
}

func TestBuildLowEndHDD(t *testing.T) {
	p := load(t, "lowend_hdd.json", cpuinfo.Info{Supported: true, Vendor: "GenuineIntel", ISA: []string{"SSE2", "AVX2"}})
	if len(p.GPUs) != 1 || p.GPUs[0].Type != "no_driver" || p.GPUs[0].DedicatedMBSource != "unavailable" {
		t.Fatalf("gpu: %+v", p.GPUs)
	}
	if p.Disks[0].Media != "HDD" || p.Disks[0].Bus != "SATA" || p.SystemDriveMedia != "HDD" {
		t.Fatalf("disk: %+v", p.Disks)
	}
	want := []string{ClassT2, ClassT3, ClassT4}
	if !reflect.DeepEqual(p.Classes, want) {
		t.Fatalf("classes: got %v want %v", p.Classes, want)
	}
	if p.Memory.TotalMB != 4000 {
		t.Fatalf("memory: %+v", p.Memory)
	}
	if len(p.Warnings) == 0 {
		t.Fatal("expected a no_driver warning")
	}
}

func TestBuildRejectsGarbage(t *testing.T) {
	if _, err := Build([]byte("not json"), cpuinfo.Info{}, fixedNow, "t"); err == nil {
		t.Fatal("expected error")
	}
}

func TestClassifyGPU(t *testing.T) {
	cases := []struct {
		name, pnp string
		mem       int64
		typ, conf string
	}{
		{"Intel(R) UHD Graphics 620", `PCI\VEN_8086&DEV_5917`, 128 << 20, "integrated", "high"},
		{"Intel(R) Arc(TM) A770 Graphics", `PCI\VEN_8086&DEV_56A0`, 16 << 30, "discrete", "high"},
		{"Intel(R) Arc(TM) 140V GPU", `PCI\VEN_8086&DEV_64A0`, 0, "integrated", "high"},
		{"AMD Radeon(TM) Graphics", `PCI\VEN_1002&DEV_1638`, 512 << 20, "integrated", "high"},
		{"AMD Radeon 780M", `PCI\VEN_1002&DEV_15BF`, 512 << 20, "integrated", "high"},
		{"AMD Radeon RX 7600", `PCI\VEN_1002&DEV_7480`, 8 << 30, "discrete", "high"},
		{"AMD Radeon Unknown Model", `PCI\VEN_1002&DEV_FFFF`, 4 << 30, "discrete", "low"},
		{"NVIDIA GeForce MX450", `PCI\VEN_10DE&DEV_1F97`, 2 << 30, "discrete", "high"},
		{"Microsoft Basic Render Driver", `ROOT\BasicRender`, 0, "software", "high"},
		{"Microsoft Basic Display Adapter", `PCI\VEN_8086&DEV_5916`, 0, "no_driver", "high"},
		{"Parsec Virtual Display Adapter", `ROOT\DISPLAY\0000`, 0, "virtual", "high"},
	}
	for _, c := range cases {
		_, typ, conf := classifyGPU(c.name, c.pnp, c.mem)
		if typ != c.typ || conf != c.conf {
			t.Errorf("%s: got %s/%s want %s/%s", c.name, typ, conf, c.typ, c.conf)
		}
	}
}

func TestNormalizeMedia(t *testing.T) {
	cases := [][4]string{
		{"HDD", "SATA", "HDD", "reported"},
		{"4", "NVMe", "SSD", "reported"},
		{"Unspecified", "NVMe", "SSD", "inferred_from_nvme_bus"},
		{"0", "USB", "Unknown", "unspecified"},
	}
	for _, c := range cases {
		m, s := normalizeMedia(c[0], c[1])
		if m != c[2] || s != c[3] {
			t.Errorf("%v: got %s/%s", c, m, s)
		}
	}
}

func TestFlexInt(t *testing.T) {
	cases := map[string]int64{`123`: 123, `"456"`: 456, `[0,0,0,2]`: 33554432, `1.7E10`: 17000000000}
	for in, want := range cases {
		var f flexInt
		if err := json.Unmarshal([]byte(in), &f); err != nil || !f.Valid || f.Value != want {
			t.Errorf("%s: got %+v err %v", in, f, err)
		}
	}
	for _, in := range []string{`null`, `{"Length":4}`, `{}`} {
		var f flexInt
		if err := json.Unmarshal([]byte(in), &f); err != nil || f.Valid {
			t.Errorf("%s: %+v err %v", in, f, err)
		}
	}
	var f flexInt
	if err := json.Unmarshal([]byte(`{"value":8585740288,"Count":1}`), &f); err != nil || !f.Valid || f.Value != 8585740288 {
		t.Errorf("wrapped value: %+v err %v", f, err)
	}
}

func TestRegistryObjectDoesNotBreakVRAM(t *testing.T) {
	raw := []byte(`{"gpu":[{"Name":"NVIDIA GeForce RTX 4060 Laptop GPU","AdapterRAM":4293918720,"PNPDeviceID":"PCI\\VEN_10DE&DEV_28A0","Status":"OK"}],
"gpumem":[{"DriverDesc":"NVIDIA GeForce RTX 4060 Laptop GPU","QwMemorySize":{"value":8585740288},"MemorySize":{"Length":4}},
          {"DriverDesc":"Intel(R) Iris(R) Xe Graphics","QwMemorySize":{"SomeProp":1},"MemorySize":null}],
"cs":{"TotalPhysicalMemory":16857104384},"os":{"FreePhysicalMemory":1},"pdisk":[],"part":[],"net":[],"battery":0,"sysdrive":"C:"}`)
	p, err := Build(raw, cpuinfo.Info{Supported: true}, fixedNow, "t")
	if err != nil {
		t.Fatal(err)
	}
	if g := p.GPUs[0]; g.DedicatedMB != 8188 || g.DedicatedMBSource != "registry_qwMemorySize" {
		t.Fatalf("gpu: %+v warnings %v", g, p.Warnings)
	}
	for _, w := range p.Warnings {
		if strings.Contains(w, "unreadable") {
			t.Fatalf("unexpected warning %q", w)
		}
	}
}
