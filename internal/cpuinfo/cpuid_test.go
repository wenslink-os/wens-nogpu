package cpuinfo

import (
	"runtime"
	"testing"
)

func TestDetect(t *testing.T) {
	info := Detect()
	if runtime.GOARCH != "amd64" {
		if info.Supported {
			t.Fatal("non-amd64 must report Supported=false")
		}
		return
	}
	if !info.Supported {
		t.Fatal("amd64 must report Supported=true")
	}
	switch info.Vendor {
	case "GenuineIntel", "AuthenticAMD", "HygonGenuine", "CentaurHauls", "  Shanghai  ":
	default:
		t.Logf("unrecognised vendor %q", info.Vendor)
	}
	if len(info.Vendor) != 12 {
		t.Fatalf("vendor string must be 12 bytes, got %q", info.Vendor)
	}
	if !info.Has("SSE2") {
		t.Fatal("every amd64 CPU supports SSE2")
	}
	if info.Has("AVX2") && !info.Has("AVX") {
		t.Fatal("AVX2 reported without AVX")
	}
	t.Logf("vendor=%s brand=%q isa=%v hybrid=%v", info.Vendor, info.Brand, info.ISA, info.Hybrid)
}
