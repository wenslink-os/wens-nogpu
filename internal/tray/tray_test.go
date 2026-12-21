package tray

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/cpuinfo"
	"github.com/wenslink-os/wens-nogpu/internal/profile"
)

func walk(items []Item, f func(Item)) {
	for _, it := range items {
		f(it)
		walk(it.Children, f)
	}
}

func find(items []Item, id int) (Item, bool) {
	var out Item
	ok := false
	walk(items, func(it Item) {
		if it.ID == id {
			out, ok = it, true
		}
	})
	return out, ok
}

func TestEveryMenuIDResolves(t *testing.T) {
	seen := map[int]bool{}
	walk(Build(State{}, "test"), func(it Item) {
		if it.ID == 0 {
			return
		}
		if seen[it.ID] {
			t.Errorf("duplicate menu ID %d", it.ID)
		}
		seen[it.ID] = true
		if Resolve(it.ID, "m.gguf").Kind == KindNone {
			t.Errorf("menu item %q (ID %d) has no action", it.Label, it.ID)
		}
	})
	for id := IDStatus; id <= IDExit; id++ {
		if !seen[id] {
			t.Errorf("ID %d is not in the menu", id)
		}
	}
	if Resolve(0, "").Kind != KindNone || Resolve(999, "").Kind != KindNone {
		t.Error("unknown IDs must resolve to KindNone")
	}
}

func TestMenuState(t *testing.T) {
	idle := Build(State{}, "0.7.0")
	running := Build(State{HostRunning: true, AIRunning: true, PowerChanged: true, Autostart: true, ModelPath: `C:\m\qwen.gguf`, Busy: "Status"}, "0.7.0")
	check := func(menu []Item, id int, disabled bool) {
		t.Helper()
		it, ok := find(menu, id)
		if !ok {
			t.Fatalf("ID %d missing", id)
		}
		if it.Disabled != disabled {
			t.Errorf("%q disabled=%v, want %v", it.Label, it.Disabled, disabled)
		}
	}
	check(idle, IDHostStart, false)
	check(idle, IDHostStop, true)
	check(idle, IDAIStop, true)
	check(idle, IDAIOpenChat, true)
	check(idle, IDPowerRestore, true)
	check(idle, IDStatus, false)
	check(running, IDHostStart, true)
	check(running, IDHostStop, false)
	check(running, IDAIStart, true)
	check(running, IDAIChooseModel, true)
	check(running, IDAIStop, false)
	check(running, IDPowerRestore, false)
	check(running, IDStatus, true)

	if it, _ := find(running, IDAutostart); !it.Checked {
		t.Error("autostart should be checked")
	}
	if it, _ := find(running, IDAIStart); !strings.Contains(it.Label, "qwen.gguf") {
		t.Errorf("AI start label %q should name the model", it.Label)
	}
	if it, _ := find(running, IDStatus); it.Label != "Working: Status" {
		t.Errorf("status label %q", it.Label)
	}
	if it, _ := find(idle, IDExit); !strings.HasSuffix(it.Label, "0.7.0") {
		t.Errorf("exit label %q should carry the version", it.Label)
	}
}

func TestResolveArgs(t *testing.T) {
	cases := []struct {
		id    int
		model string
		kind  Kind
		args  []string
	}{
		{IDStatus, "", KindRun, []string{"profile", "--compact"}},
		{IDPowerPerformance, "", KindRun, []string{"igpu", "power", "--mode", "performance"}},
		{IDPowerBalanced, "", KindRun, []string{"igpu", "power", "--mode", "balanced"}},
		{IDPowerRestore, "", KindRun, []string{"igpu", "power", "--restore"}},
		{IDPrefPower, "", KindPickExe, []string{"igpu", "prefer", "--gpu", "power"}},
		{IDPrefHigh, "", KindPickExe, []string{"igpu", "prefer", "--gpu", "high"}},
		{IDPrefDefault, "", KindPickExe, []string{"igpu", "prefer", "--gpu", "default"}},
		{IDHostStart, "", KindManaged, []string{"remote", "host", "run"}},
		{IDHostStatus, "", KindRun, []string{"remote", "host", "status"}},
		{IDAIStart, `C:\m\a b.gguf`, KindManaged, []string{"ai", "run", "--model", `C:\m\a b.gguf`, "--port", "8080"}},
		{IDAIStart, "", KindPickModel, nil},
	}
	for _, c := range cases {
		a := Resolve(c.id, c.model)
		if a.Kind != c.kind || !reflect.DeepEqual(a.Args, c.args) {
			t.Errorf("Resolve(%d, %q) = kind %d args %q; want kind %d args %q", c.id, c.model, a.Kind, a.Args, c.kind, c.args)
		}
	}
	if a := Resolve(IDHostStop, ""); a.Kind != KindStop || a.Group != GroupHost {
		t.Errorf("host stop: %+v", a)
	}
	if a := Resolve(IDAIStop, ""); a.Kind != KindStop || a.Group != GroupAI {
		t.Errorf("ai stop: %+v", a)
	}
	if a := Resolve(IDAIOpenChat, ""); a.URL != "http://127.0.0.1:8080" {
		t.Errorf("chat URL %q", a.URL)
	}
}

func TestLastLogLine(t *testing.T) {
	cases := map[string]string{
		"": "",
		"[12:00:01] first\r\n[12:00:02] power plan: A -> B; undo\r\n\r\n": "power plan: A -> B; undo",
		"error: Sunshine is not installed\n":                              "Sunshine is not installed",
		"plain line":                                                      "plain line",
		"[bad] x":                                                         "[bad] x",
	}
	for in, want := range cases {
		if got := LastLogLine(in); got != want {
			t.Errorf("LastLogLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusTextFromRealProfile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "profile", "testdata", "msi_katana.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.Build(raw, cpuinfo.Info{}, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), "test")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	text, err := StatusText(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CPU: 13th Gen Intel(R) Core(TM) i9-13900H", "RTX 4060", "Iris(R) Xe", "RAM: "} {
		if !strings.Contains(text, want) {
			t.Errorf("status text missing %q:\n%s", want, text)
		}
	}
	if _, err := StatusText([]byte("not json")); err == nil {
		t.Error("expected an error for bad JSON")
	}
}

func TestHostText(t *testing.T) {
	got, err := HostText([]byte(`{"hint":"Sunshine is answering","installed":true,"ipv4":["192.168.1.11"]}`))
	if err != nil || got != "Sunshine is answering. This PC: 192.168.1.11" {
		t.Errorf("got %q, %v", got, err)
	}
	got, _ = HostText([]byte(`{"installed":false}`))
	if !strings.Contains(got, "remote host install") {
		t.Errorf("not-installed text %q", got)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "tray.json")
	s, err := LoadSettings(p)
	if err != nil || s.ModelPath != "" {
		t.Fatalf("missing file: %+v %v", s, err)
	}
	if err := SaveSettings(p, Settings{ModelPath: `C:\models\x.gguf`}); err != nil {
		t.Fatal(err)
	}
	s, err = LoadSettings(p)
	if err != nil || s.ModelPath != `C:\models\x.gguf` {
		t.Fatalf("round trip: %+v %v", s, err)
	}
}

func makeICO(widths []int) []byte {
	n := len(widths)
	hdr := make([]byte, 6+16*n)
	binary.LittleEndian.PutUint16(hdr[2:], 1)
	binary.LittleEndian.PutUint16(hdr[4:], uint16(n))
	var data []byte
	for i, w := range widths {
		e := hdr[6+16*i:]
		if w < 256 {
			e[0], e[1] = byte(w), byte(w)
		}
		img := []byte{byte(w), byte(w >> 8), 0xAA}
		binary.LittleEndian.PutUint32(e[8:], uint32(len(img)))
		binary.LittleEndian.PutUint32(e[12:], uint32(len(hdr)+len(data)))
		data = append(data, img...)
	}
	return append(hdr, data...)
}

func TestIconImage(t *testing.T) {
	ico := makeICO([]int{16, 32, 256})
	cases := map[int]int{16: 16, 20: 32, 32: 32, 48: 256, 300: 256}
	for size, want := range cases {
		img, w, err := IconImage(ico, size)
		if err != nil || w != want || int(img[0])|int(img[1])<<8 != want {
			t.Errorf("size %d: got width %d img %v err %v, want %d", size, w, img, err, want)
		}
	}
	if _, _, err := IconImage([]byte("nope"), 16); err == nil {
		t.Error("expected error for non-ico")
	}
	bad := makeICO([]int{16})
	binary.LittleEndian.PutUint32(bad[6+12:], 9999)
	if _, _, err := IconImage(bad, 16); err == nil {
		t.Error("expected error for out-of-range offset")
	}
}

func TestShippedIconParses(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "cmd", "wens-nogpu-tray", "wens-nogpu.ico"))
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{16, 20, 24, 32} {
		img, w, err := IconImage(b, size)
		if err != nil || w < size || len(img) < 8 || string(img[1:4]) != "PNG" {
			t.Errorf("size %d: width %d err %v", size, w, err)
		}
	}
}
