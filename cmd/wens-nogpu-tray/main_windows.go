//go:build windows

// Command wens-nogpu-tray is a notification-area (system tray) front end for
// wens-nogpu.exe. It runs the CLI for every action, so all logic stays in
// one place; processes it starts (Sunshine, llama-server) are kept in Windows
// job objects so the tray can stop exactly those and nothing else.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/wenslink-os/wens-nogpu/internal/tray"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

//go:embed wens-nogpu.ico
var iconFile []byte

const (
	appTitle   = "wens-nogpu"
	runValue   = "wens-nogpu-tray"
	mutexName  = `Local\wens-nogpu-tray`
	className  = "WensNoGPUTray"
	cliTimeout = 10 * time.Minute
)

type app struct {
	hwnd           uintptr
	icon           uintptr
	taskbarCreated uint32
	cli            string
	self           string
	stateDir       string
	settingsPath   string

	mu       sync.Mutex
	settings tray.Settings
	busy     map[string]int
	busyLast string
	niMu     sync.Mutex

	jobs map[string]*job
}

var theApp *app

func main() {
	runtime.LockOSThread()
	if len(os.Args) > 1 && os.Args[1] == "--selftest" {
		os.Exit(selfTest(os.Args[2:]))
	}
	if err := run(); err != nil {
		messageBox(err.Error(), appTitle, mbOK|mbIconError)
		os.Exit(1)
	}
}

func run() error {
	r, _, e := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(u16(mutexName))))
	if r == 0 {
		return fmt.Errorf("create mutex: %v", e)
	}
	if errno, ok := e.(syscall.Errno); ok && errno == errorAlreadyExists {
		messageBox("wens-nogpu is already running in the notification area.\nClick the ^ arrow next to the clock if you cannot see its icon.", appTitle, mbOK|mbIconInfo)
		return nil
	}

	self, err := os.Executable()
	if err != nil {
		return err
	}
	cli := filepath.Join(filepath.Dir(self), "wens-nogpu.exe")
	if _, err := os.Stat(cli); err != nil {
		if p, lerr := exec.LookPath("wens-nogpu.exe"); lerr == nil {
			cli = p
		} else {
			return fmt.Errorf("wens-nogpu.exe was not found next to %s or on PATH", filepath.Base(self))
		}
	}
	stateDir, err := stateDirectory()
	if err != nil {
		return err
	}
	a := &app{
		cli:          cli,
		self:         self,
		stateDir:     stateDir,
		settingsPath: filepath.Join(stateDir, "tray.json"),
		busy:         map[string]int{},
		jobs:         map[string]*job{},
	}
	a.settings, _ = tray.LoadSettings(a.settingsPath)
	for _, g := range []string{tray.GroupHost, tray.GroupAI} {
		j, err := newJob()
		if err != nil {
			return err
		}
		a.jobs[g] = j
	}
	theApp = a
	if err := a.createWindow(); err != nil {
		return err
	}
	a.loadIcon()
	if err := a.addIcon(); err != nil {
		return err
	}
	a.notify("wens-nogpu is running", "Right-click the icon for power, GPU, remote host and AI tools.", niifInfo)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

// stateDirectory matches the CLI: %LOCALAPPDATA%\wens-nogpu\state, or
// %WENS_NOGPU_HOME%\state when that variable is set.
func stateDirectory() (string, error) {
	if v := os.Getenv("WENS_NOGPU_HOME"); v != "" {
		return filepath.Join(v, "state"), nil
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, "wens-nogpu", "state"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "wens-nogpu", "state"), nil
}

func (a *app) createWindow() error {
	inst, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassExW{
		WndProc:   syscall.NewCallback(wndProc),
		Instance:  inst,
		ClassName: u16(className),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, e := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("register window class: %v", e)
	}
	h, _, e := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(u16(className))), uintptr(unsafe.Pointer(u16(appTitle))),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("create window: %v", e)
	}
	a.hwnd = h
	tc, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	a.taskbarCreated = uint32(tc)
	return nil
}

func (a *app) loadIcon() {
	size, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	if size == 0 {
		size = 16
	}
	if img, _, err := tray.IconImage(iconFile, int(size)); err == nil {
		h, _, _ := procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&img[0])), uintptr(len(img)), 1, 0x00030000, size, size, 0)
		if h != 0 {
			a.icon = h
			return
		}
	}
	a.icon, _, _ = procLoadIconW.Call(0, 32512) // IDI_APPLICATION
}

func (a *app) baseNID() notifyIconDataW {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.hwnd
	nid.UID = 1
	return nid
}

func (a *app) addIcon() error {
	a.niMu.Lock()
	defer a.niMu.Unlock()
	nid := a.baseNID()
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = a.icon
	copyUTF16(nid.SzTip[:], "wens-nogpu "+version)
	if r, _, e := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); r == 0 {
		return fmt.Errorf("add notification icon: %v", e)
	}
	return nil
}

func (a *app) removeIcon() {
	a.niMu.Lock()
	defer a.niMu.Unlock()
	nid := a.baseNID()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

// notify shows a balloon (a toast on Windows 10/11). Safe from any goroutine.
func (a *app) notify(title, text string, flags uint32) {
	a.niMu.Lock()
	defer a.niMu.Unlock()
	nid := a.baseNID()
	nid.UFlags = nifInfo
	nid.DwInfoFlags = flags
	copyUTF16(nid.SzInfoTitle[:], title)
	if text == "" {
		text = " "
	}
	copyUTF16(nid.SzInfo[:], text)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func wndProc(hwnd, msgID, wp, lp uintptr) uintptr {
	a := theApp
	m := uint32(msgID)
	switch {
	case m == wmTrayIcon:
		if lp&0xffff == wmRButtonUp || lp&0xffff == wmLButtonUp {
			a.showMenu()
		}
		return 0
	case a != nil && m == a.taskbarCreated && m != 0:
		a.addIcon()
		return 0
	case m == wmDestroy:
		a.removeIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(m), wp, lp)
	return r
}

func (a *app) state() tray.State {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, powerErr := os.Stat(filepath.Join(a.stateDir, "power.json"))
	_, auto := regGetString(runValue)
	return tray.State{
		HostRunning:  a.jobs[tray.GroupHost].active() > 0,
		AIRunning:    a.jobs[tray.GroupAI].active() > 0,
		PowerChanged: powerErr == nil,
		Autostart:    auto,
		ModelPath:    a.settings.ModelPath,
		Busy:         a.busyLabel(),
	}
}

func (a *app) busyLabel() string {
	if len(a.busy) == 0 {
		return ""
	}
	if _, ok := a.busy[a.busyLast]; ok {
		return a.busyLast
	}
	for k := range a.busy {
		return k
	}
	return ""
}

func buildMenu(items []tray.Item) uintptr {
	h, _, _ := procCreatePopupMenu.Call()
	for _, it := range items {
		switch {
		case len(it.Children) > 0:
			sub := buildMenu(it.Children)
			procAppendMenuW.Call(h, mfPopup|mfString, sub, uintptr(unsafe.Pointer(u16(it.Label))))
		case it.ID == 0:
			procAppendMenuW.Call(h, mfSeparator, 0, 0)
		default:
			var f uintptr = mfString
			if it.Checked {
				f |= mfChecked
			}
			if it.Disabled {
				f |= mfGrayed
			}
			procAppendMenuW.Call(h, f, uintptr(it.ID), uintptr(unsafe.Pointer(u16(it.Label))))
		}
	}
	return h
}

func (a *app) showMenu() {
	menu := buildMenu(tray.Build(a.state(), version))
	defer procDestroyMenu.Call(menu) // also destroys submenus
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.hwnd)
	id, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	procPostMessageW.Call(a.hwnd, wmNull, 0, 0)
	if id != 0 {
		a.handle(int(id))
	}
}

func (a *app) handle(id int) {
	a.mu.Lock()
	model := a.settings.ModelPath
	a.mu.Unlock()
	act := tray.Resolve(id, model)
	switch act.Kind {
	case tray.KindRun:
		a.runAsync(act, act.Args)
	case tray.KindPickExe:
		exe, ok := pickFile(a.hwnd, "Choose the program (.exe) to set the GPU preference for", "Programs (*.exe)\x00*.exe\x00", "")
		if ok {
			a.runAsync(act, append(append([]string(nil), act.Args...), exe))
		}
	case tray.KindPickModel:
		dir := ""
		if model != "" {
			dir = filepath.Dir(model)
		}
		m, ok := pickFile(a.hwnd, "Choose a GGUF model for the AI server", "GGUF models (*.gguf)\x00*.gguf\x00", dir)
		if !ok {
			return
		}
		a.mu.Lock()
		a.settings.ModelPath = m
		s := a.settings
		a.mu.Unlock()
		if err := tray.SaveSettings(a.settingsPath, s); err != nil {
			a.notify("AI server", "Could not save the model choice: "+err.Error(), niifWarning)
		}
		if a.jobs[tray.GroupAI].active() == 0 {
			a.startManaged(tray.Resolve(tray.IDAIStart, m))
		}
	case tray.KindManaged:
		a.startManaged(act)
	case tray.KindStop:
		j := a.jobs[act.Group]
		if j.active() == 0 {
			a.notify(act.Title, "Nothing started from the tray is running.", niifInfo)
			return
		}
		if err := j.terminate(); err != nil {
			a.notify(act.Title, "Stop failed: "+err.Error(), niifError)
			return
		}
		a.notify(act.Title, "Stopped.", niifInfo)
	case tray.KindAutostart:
		a.toggleAutostart()
	case tray.KindOpenURL:
		openURL(act.URL)
	case tray.KindExit:
		a.exit()
	}
}

func (a *app) toggleAutostart() {
	if _, on := regGetString(runValue); on {
		if err := regDelete(runValue); err != nil {
			a.notify("Start with Windows", "Could not turn it off: "+err.Error(), niifError)
			return
		}
		a.notify("Start with Windows", "Off. The tray will not start when you sign in.", niifInfo)
		return
	}
	if err := regSetString(runValue, `"`+a.self+`"`); err != nil {
		a.notify("Start with Windows", "Could not turn it on: "+err.Error(), niifError)
		return
	}
	a.notify("Start with Windows", "On. The tray starts when you sign in.", niifInfo)
}

func (a *app) exit() {
	var running []string
	if a.jobs[tray.GroupHost].active() > 0 {
		running = append(running, "Sunshine (remote host)")
	}
	if a.jobs[tray.GroupAI].active() > 0 {
		running = append(running, "the AI server")
	}
	if len(running) > 0 {
		text := strings.Join(running, " and ") + " started from the tray is still running.\n\n" +
			"Yes: stop it and exit.\nNo: leave it running and exit.\nCancel: keep the tray open."
		switch messageBox(text, appTitle, mbYesNoCancel|mbIconWarning) {
		case idYes:
			for _, j := range a.jobs {
				if j.active() > 0 {
					j.terminate()
				}
			}
		case idNo:
		default:
			return
		}
	}
	procPostMessageW.Call(a.hwnd, wmClose, 0, 0)
}

func (a *app) setBusy(title string, delta int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.busy[title] += delta
	if a.busy[title] <= 0 {
		delete(a.busy, title)
	} else {
		a.busyLast = title
	}
}

func hiddenCmd(ctx context.Context, exe string, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if ctx != nil {
		cmd = exec.CommandContext(ctx, exe, args...)
	} else {
		cmd = exec.Command(exe, args...)
	}
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

// runAsync runs the CLI once in the background and reports the result.
func (a *app) runAsync(act tray.Action, args []string) {
	a.setBusy(act.Title, 1)
	if act.Output == tray.OutProfile {
		a.notify(act.Title, "Collecting hardware details, this takes a few seconds...", niifInfo)
	}
	go func() {
		defer a.setBusy(act.Title, -1)
		ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
		defer cancel()
		var stdout, stderr bytes.Buffer
		cmd := hiddenCmd(ctx, a.cli, args...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if err != nil {
			msg := tray.LastLogLine(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			a.notify(act.Title, msg, niifError)
			return
		}
		switch act.Output {
		case tray.OutProfile:
			text, ferr := tray.StatusText(stdout.Bytes())
			if ferr != nil {
				a.notify(act.Title, ferr.Error(), niifError)
				return
			}
			messageBox(text, "wens-nogpu status", mbOK|mbIconInfo)
		case tray.OutHost:
			text, ferr := tray.HostText(stdout.Bytes())
			if ferr != nil {
				a.notify(act.Title, ferr.Error(), niifError)
				return
			}
			a.notify(act.Title, text, niifInfo)
		default:
			msg := tray.LastLogLine(stderr.String())
			if msg == "" {
				msg = "Done."
			}
			a.notify(act.Title, msg, niifInfo)
		}
	}()
}

// startManaged starts a long-running CLI command inside the group's job and
// checks a few seconds later that something is still running.
func (a *app) startManaged(act tray.Action) {
	j := a.jobs[act.Group]
	if j.active() > 0 {
		a.notify(act.Title, "Already running.", niifInfo)
		return
	}
	if err := os.MkdirAll(a.stateDir, 0o755); err != nil {
		a.notify(act.Title, err.Error(), niifError)
		return
	}
	logPath := filepath.Join(a.stateDir, "tray-"+act.Group+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		a.notify(act.Title, err.Error(), niifError)
		return
	}
	cmd := hiddenCmd(nil, a.cli, act.Args...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := j.start(cmd); err != nil {
		logFile.Close()
		a.notify(act.Title, "Could not start: "+err.Error(), niifError)
		return
	}
	a.notify(act.Title, "Starting...", niifInfo)
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		logFile.Close()
	}()
	go func() {
		wait := 4 * time.Second
		var exitErr error
		exited := false
		select {
		case exitErr = <-done:
			exited = true
			if exitErr == nil && act.Group == tray.GroupHost {
				// 'remote host run' returns once Sunshine is launched.
				time.Sleep(wait)
			}
		case <-time.After(wait):
		}
		if (exited && exitErr != nil) || j.active() == 0 {
			b, _ := os.ReadFile(logPath)
			msg := tray.LastLogLine(string(b))
			if msg == "" && exitErr != nil {
				msg = exitErr.Error()
			}
			if msg == "" {
				msg = "It stopped right after starting."
			}
			a.notify(act.Title, msg+" (log: "+logPath+")", niifError)
			return
		}
		switch act.Group {
		case tray.GroupHost:
			a.notify(act.Title, "Sunshine started in its own window. Its ports open after about 30 seconds. Settings: "+tray.SunshineURL, niifInfo)
		case tray.GroupAI:
			a.notify(act.Title, fmt.Sprintf("Loading the model; chat opens at "+tray.ChatURLTemplate+" when ready.", tray.AIPort), niifInfo)
		}
	}()
}
