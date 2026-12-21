// Package tray holds the platform-independent parts of the wens-nogpu tray
// app: the menu model, the mapping from menu items to CLI calls, the text
// shown in notifications, and the icon file parser. The Windows UI itself
// lives in cmd/wens-nogpu-tray.
package tray

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wenslink-os/wens-nogpu/internal/profile"
)

// Menu item IDs. Zero is reserved: TrackPopupMenu returns 0 when the menu
// is dismissed.
const (
	IDStatus = iota + 1
	IDPowerPerformance
	IDPowerBalanced
	IDPowerRestore
	IDHostStart
	IDHostStop
	IDHostStatus
	IDHostSettings
	IDAIStart
	IDAIChooseModel
	IDAIStop
	IDAIOpenChat
	IDPrefPower
	IDPrefHigh
	IDPrefDefault
	IDAutostart
	IDReadme
	IDExit
)

// AIPort is the port the tray starts llama-server on.
const AIPort = 8080

// URLs opened from the menu.
const (
	ReadmeURL       = "https://github.com/wenslink-os/wens-nogpu#readme"
	SunshineURL     = "https://localhost:47990"
	ChatURLTemplate = "http://127.0.0.1:%d"
)

// Item is one menu entry. An item with Children is a submenu; an item with
// ID 0 and no Children is a separator.
type Item struct {
	ID       int
	Label    string
	Checked  bool
	Disabled bool
	Children []Item
}

// State is what the menu needs to know when it is opened.
type State struct {
	HostRunning  bool   // a Sunshine started from the tray is running
	AIRunning    bool   // an AI server started from the tray is running
	PowerChanged bool   // wens-nogpu changed the power plan and can restore it
	Autostart    bool   // the tray starts with Windows
	ModelPath    string // last model chosen for the AI server
	Busy         string // label of an action still running, or ""
}

func sep() Item { return Item{} }

// Build returns the tray menu for st.
func Build(st State, version string) []Item {
	status := "Status"
	if st.Busy != "" {
		status = "Working: " + st.Busy
	}
	aiStart := "Start (choose a model)"
	if st.ModelPath != "" {
		aiStart = "Start with " + filepath.Base(st.ModelPath)
	}
	return []Item{
		{ID: IDStatus, Label: status, Disabled: st.Busy != ""},
		sep(),
		{Label: "Power plan", Children: []Item{
			{ID: IDPowerPerformance, Label: "High performance"},
			{ID: IDPowerBalanced, Label: "Balanced"},
			{ID: IDPowerRestore, Label: "Restore previous plan", Disabled: !st.PowerChanged},
		}},
		{Label: "App GPU preference", Children: []Item{
			{ID: IDPrefPower, Label: "Integrated GPU (power saving)..."},
			{ID: IDPrefHigh, Label: "Dedicated GPU (high performance)..."},
			{ID: IDPrefDefault, Label: "Windows default..."},
		}},
		{Label: hostLabel(st.HostRunning), Children: []Item{
			{ID: IDHostStart, Label: "Start", Disabled: st.HostRunning},
			{ID: IDHostStop, Label: "Stop", Disabled: !st.HostRunning},
			{ID: IDHostStatus, Label: "Check ports"},
			{ID: IDHostSettings, Label: "Open Sunshine settings"},
		}},
		{Label: aiLabel(st.AIRunning), Children: []Item{
			{ID: IDAIStart, Label: aiStart, Disabled: st.AIRunning},
			{ID: IDAIChooseModel, Label: "Choose model...", Disabled: st.AIRunning},
			{ID: IDAIStop, Label: "Stop", Disabled: !st.AIRunning},
			{ID: IDAIOpenChat, Label: "Open chat in browser", Disabled: !st.AIRunning},
		}},
		sep(),
		{ID: IDAutostart, Label: "Start with Windows", Checked: st.Autostart},
		{ID: IDReadme, Label: "Help (README)"},
		{ID: IDExit, Label: "Exit wens-nogpu " + version},
	}
}

func hostLabel(running bool) string {
	if running {
		return "Remote host (running)"
	}
	return "Remote host (Sunshine)"
}

func aiLabel(running bool) string {
	if running {
		return "AI server (running)"
	}
	return "AI server (llama.cpp)"
}

// Kind says how the UI carries out an action.
type Kind int

const (
	KindNone      Kind = iota
	KindRun            // run the CLI once and report its result
	KindManaged        // start a long-running process the tray owns
	KindStop           // stop a process the tray owns
	KindPickExe        // ask for an .exe, then run the CLI with it appended
	KindPickModel      // ask for a .gguf model and remember it
	KindAutostart      // toggle starting with Windows
	KindOpenURL        // open a URL in the default browser
	KindExit           // quit the tray
)

// Group names for processes the tray owns.
const (
	GroupHost = "host"
	GroupAI   = "ai"
)

// Action is what a menu item does.
type Action struct {
	Kind   Kind
	Title  string   // short name for notifications
	Args   []string // CLI arguments (KindRun, KindManaged, KindPickExe)
	Group  string   // GroupHost or GroupAI (KindManaged, KindStop)
	URL    string   // KindOpenURL
	Output Output   // how to turn the CLI output into a message
}

// Output selects the formatter for a CLI result.
type Output int

const (
	OutLastLog Output = iota // last log line on stderr
	OutProfile               // profile JSON on stdout
	OutHost                  // remote host status JSON on stdout
)

// Resolve maps a menu ID to its action. modelPath is the remembered model
// for the AI server; when it is empty, starting the server asks for one.
func Resolve(id int, modelPath string) Action {
	switch id {
	case IDStatus:
		return Action{Kind: KindRun, Title: "Status", Args: []string{"profile", "--compact"}, Output: OutProfile}
	case IDPowerPerformance:
		return Action{Kind: KindRun, Title: "Power plan", Args: []string{"igpu", "power", "--mode", "performance"}}
	case IDPowerBalanced:
		return Action{Kind: KindRun, Title: "Power plan", Args: []string{"igpu", "power", "--mode", "balanced"}}
	case IDPowerRestore:
		return Action{Kind: KindRun, Title: "Power plan", Args: []string{"igpu", "power", "--restore"}}
	case IDPrefPower:
		return Action{Kind: KindPickExe, Title: "GPU preference", Args: []string{"igpu", "prefer", "--gpu", "power"}}
	case IDPrefHigh:
		return Action{Kind: KindPickExe, Title: "GPU preference", Args: []string{"igpu", "prefer", "--gpu", "high"}}
	case IDPrefDefault:
		return Action{Kind: KindPickExe, Title: "GPU preference", Args: []string{"igpu", "prefer", "--gpu", "default"}}
	case IDHostStart:
		return Action{Kind: KindManaged, Title: "Remote host", Group: GroupHost, Args: []string{"remote", "host", "run"}}
	case IDHostStop:
		return Action{Kind: KindStop, Title: "Remote host", Group: GroupHost}
	case IDHostStatus:
		return Action{Kind: KindRun, Title: "Remote host", Args: []string{"remote", "host", "status"}, Output: OutHost}
	case IDHostSettings:
		return Action{Kind: KindOpenURL, Title: "Sunshine settings", URL: SunshineURL}
	case IDAIStart:
		if modelPath == "" {
			return Action{Kind: KindPickModel, Title: "AI server"}
		}
		return Action{Kind: KindManaged, Title: "AI server", Group: GroupAI, Args: AIArgs(modelPath)}
	case IDAIChooseModel:
		return Action{Kind: KindPickModel, Title: "AI server"}
	case IDAIStop:
		return Action{Kind: KindStop, Title: "AI server", Group: GroupAI}
	case IDAIOpenChat:
		return Action{Kind: KindOpenURL, Title: "AI chat", URL: fmt.Sprintf(ChatURLTemplate, AIPort)}
	case IDAutostart:
		return Action{Kind: KindAutostart, Title: "Start with Windows"}
	case IDReadme:
		return Action{Kind: KindOpenURL, Title: "Help", URL: ReadmeURL}
	case IDExit:
		return Action{Kind: KindExit}
	}
	return Action{Kind: KindNone}
}

// AIArgs returns the CLI arguments that start the AI server on model.
func AIArgs(model string) []string {
	return []string{"ai", "run", "--model", model, "--port", fmt.Sprint(AIPort)}
}

// LastLogLine returns the last non-empty line of CLI log output without its
// "[hh:mm:ss] " prefix and any leading "error: ".
func LastLogLine(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		if len(l) > 11 && l[0] == '[' && l[9] == ']' && l[10] == ' ' {
			l = l[11:]
		}
		return strings.TrimPrefix(l, "error: ")
	}
	return ""
}

// StatusText turns `wens-nogpu profile --compact` output into a short report.
func StatusText(stdout []byte) (string, error) {
	var p profile.Profile
	if err := json.Unmarshal(stdout, &p); err != nil {
		return "", fmt.Errorf("unexpected profile output: %w", err)
	}
	var b strings.Builder
	if p.System.Manufacturer != "" || p.System.Model != "" {
		fmt.Fprintf(&b, "PC: %s\n", strings.TrimSpace(p.System.Manufacturer+" "+p.System.Model))
	}
	fmt.Fprintf(&b, "CPU: %s (%d cores, %d threads)\n", p.CPU.Model, p.CPU.CoresPhysical, p.CPU.Threads)
	fmt.Fprintf(&b, "RAM: %.1f GB (%.1f GB free)\n", float64(p.Memory.TotalMB)/1024, float64(p.Memory.AvailableMB)/1024)
	for _, g := range p.GPUs {
		line := fmt.Sprintf("GPU: %s [%s]", g.Name, g.Type)
		if g.DedicatedMB > 0 {
			line += fmt.Sprintf(", %d MB", g.DedicatedMB)
		}
		b.WriteString(line + "\n")
	}
	if len(p.GPUs) == 0 {
		b.WriteString("GPU: none found\n")
	}
	if p.SystemDriveMedia != "" {
		fmt.Fprintf(&b, "System drive: %s %s\n", p.SystemDrive, p.SystemDriveMedia)
	}
	if len(p.Classes) > 0 {
		cl := append([]string(nil), p.Classes...)
		sort.Strings(cl)
		fmt.Fprintf(&b, "Lanes: %s\n", strings.Join(cl, ", "))
	}
	for _, w := range p.Warnings {
		fmt.Fprintf(&b, "Note: %s\n", w)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// HostText turns `wens-nogpu remote host status` output into a short message.
func HostText(stdout []byte) (string, error) {
	var st struct {
		Hint      string   `json:"hint"`
		Installed bool     `json:"installed"`
		IPv4      []string `json:"ipv4"`
	}
	if err := json.Unmarshal(stdout, &st); err != nil {
		return "", fmt.Errorf("unexpected status output: %w", err)
	}
	if !st.Installed {
		return "Sunshine is not installed. Run in a terminal: wens-nogpu remote host install", nil
	}
	msg := st.Hint
	if len(st.IPv4) > 0 {
		msg += ". This PC: " + strings.Join(st.IPv4, ", ")
	}
	return msg, nil
}

// Settings are remembered between tray sessions.
type Settings struct {
	ModelPath string `json:"model_path,omitempty"`
}

// LoadSettings reads settings from path; a missing file gives empty settings.
func LoadSettings(path string) (Settings, error) {
	var s Settings
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}

// SaveSettings writes settings to path atomically.
func SaveSettings(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// IconImage returns the image data of the entry in an .ico file whose width
// is closest to size (preferring larger), for CreateIconFromResourceEx.
func IconImage(ico []byte, size int) ([]byte, int, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[0:]) != 0 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, 0, errors.New("not an .ico file")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	if n == 0 || len(ico) < 6+16*n {
		return nil, 0, errors.New("truncated .ico directory")
	}
	best, bestW := -1, 0
	score := func(w int) int {
		if w >= size {
			return w - size
		}
		return 1000 + size - w
	}
	for i := 0; i < n; i++ {
		w := int(ico[6+16*i])
		if w == 0 {
			w = 256
		}
		if best < 0 || score(w) < score(bestW) {
			best, bestW = i, w
		}
	}
	e := ico[6+16*best:]
	ln := int(binary.LittleEndian.Uint32(e[8:]))
	off := int(binary.LittleEndian.Uint32(e[12:]))
	if off < 0 || ln <= 0 || off+ln > len(ico) {
		return nil, 0, errors.New("icon image outside the file")
	}
	return ico[off : off+ln], bestW, nil
}
