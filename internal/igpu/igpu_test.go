package igpu

import (
	"testing"
	"time"
)

const powercfgList = "\r\nExisting Power Schemes (* Active)\r\n-----------------------------------\r\n" +
	"Power Scheme GUID: 381b4222-f694-41f0-9685-ff5bb260df2e  (Balanced) *\r\n" +
	"Power Scheme GUID: 8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c  (High performance)\r\n" +
	"Power Scheme GUID: a1841308-3541-4fab-bc81-f71556f20b4a  (Power saver)\r\n"

func TestParseSchemes(t *testing.T) {
	s := ParseSchemes(powercfgList)
	if len(s) != 3 || !s[0].Active || s[0].Name != "Balanced" || s[1].Active {
		t.Fatalf("%+v", s)
	}
	p, err := PickPerformance(s)
	if err != nil || p.GUID != SchemeHighPerformance {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := PickPerformance(s[:1]); err == nil {
		t.Fatal("expected missing high performance error")
	}
	active := ParseSchemes("Power Scheme GUID: 381B4222-F694-41F0-9685-FF5BB260DF2E  (Ausbalanciert)")
	if len(active) != 1 || active[0].GUID != SchemeBalanced {
		t.Fatalf("%+v", active)
	}
}

func TestMergePref(t *testing.T) {
	cases := []struct {
		in   string
		pref int
		want string
	}{
		{"", PrefHighPerform, "GpuPreference=2;"},
		{"SwapEffectUpgradeEnable=1;", PrefPowerSaving, "GpuPreference=1;SwapEffectUpgradeEnable=1;"},
		{"GpuPreference=2;SwapEffectUpgradeEnable=1;", PrefRemove, "SwapEffectUpgradeEnable=1;"},
		{"GpuPreference=2;", PrefRemove, ""},
		{"gpupreference=1;", PrefDefault, "GpuPreference=0;"},
	}
	for _, c := range cases {
		if got := MergePref(c.in, c.pref); got != c.want {
			t.Errorf("MergePref(%q,%d)=%q want %q", c.in, c.pref, got, c.want)
		}
	}
}

func TestParseRegQuery(t *testing.T) {
	out := "\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\DirectX\\UserGpuPreferences\r\n" +
		"    C:\\Games\\My Game\\game.exe    REG_SZ    GpuPreference=2;SwapEffectUpgradeEnable=1;\r\n\r\n"
	v, ok := ParseRegQuery(out, `C:\Games\My Game\game.exe`)
	if !ok || v != "GpuPreference=2;SwapEffectUpgradeEnable=1;" || PrefName(v) != "high" {
		t.Fatalf("%q %v", v, ok)
	}
	if PrefName("") != "default" {
		t.Fatal("empty must be default")
	}
}

func TestParsePref(t *testing.T) {
	for in, want := range map[string]int{"power": 1, "high": 2, "auto": 0, "default": -1} {
		if got, err := ParsePref(in); err != nil || got != want {
			t.Errorf("%s: %d %v", in, got, err)
		}
	}
	if _, err := ParsePref("x"); err == nil {
		t.Fatal("bad value accepted")
	}
}

func TestAssess(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	d := Assess(DriverInfo{Type: "integrated", Date: "2023-05-01"}, now)
	if d.AgeDays < 1300 || d.Advice == "ok" {
		t.Fatalf("%+v", d)
	}
	if d := Assess(DriverInfo{Type: "integrated", Date: "2026-10-01"}, now); d.Advice != "ok" {
		t.Fatalf("%+v", d)
	}
	if d := Assess(DriverInfo{Type: "no_driver"}, now); d.Advice == "ok" {
		t.Fatalf("%+v", d)
	}
}

func TestParseDriverJSON(t *testing.T) {
	rows, err := ParseDriverJSON("#< CLIXML\r\n[{\"Name\":\"Intel(R) Iris(R) Xe Graphics\",\"Date\":\"2023-05-01\",\"Resolution\":\"1920x1080\"}]")
	if err != nil || len(rows) != 1 || rows[0].Date != "2023-05-01" {
		t.Fatalf("%+v %v", rows, err)
	}
	rows, err = ParseDriverJSON(`{"Name":"A","Date":"","Resolution":""}`)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	if _, err := ParseDriverJSON("oops"); err == nil {
		t.Fatal("expected error")
	}
}
