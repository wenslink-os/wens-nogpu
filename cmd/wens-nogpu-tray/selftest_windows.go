//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/igpu"
	"github.com/wenslink-os/wens-nogpu/internal/tray"
)

// selfTest runs every tray action through the same code the menu uses,
// without clicks, and writes a PASS/FAIL report. It restores everything it
// changes (power plan, startup entry) and stops what it starts.
//
//	wens-nogpu-tray.exe --selftest [--model FILE.gguf] [--report FILE]
func selfTest(args []string) int {
	fs := flag.NewFlagSet("selftest", flag.ContinueOnError)
	model := fs.String("model", "", "GGUF model for the AI server test (skipped when empty)")
	report := fs.String("report", filepath.Join(os.TempDir(), "wens-nogpu-tray-selftest.txt"), "report file")
	if err := fs.Parse(args); err != nil {
		writeReport(*report, "FAIL arguments: "+err.Error()+"\n")
		return 2
	}
	var out bytes.Buffer
	pass, fail := 0, 0
	res := func(ok bool, name, detail string) {
		tag := "PASS"
		if ok {
			pass++
		} else {
			tag = "FAIL"
			fail++
		}
		fmt.Fprintf(&out, "%s  %-28s %s\n", tag, name, detail)
	}
	skip := func(name, detail string) { fmt.Fprintf(&out, "SKIP  %-28s %s\n", name, detail) }
	fmt.Fprintf(&out, "wens-nogpu-tray %s self-test, %s\n\n", version, time.Now().Format("2006-01-02 15:04:05"))

	self, _ := os.Executable()
	cli := filepath.Join(filepath.Dir(self), "wens-nogpu.exe")
	if _, err := os.Stat(cli); err != nil {
		res(false, "find wens-nogpu.exe", err.Error())
		writeReport(*report, out.String())
		return 1
	}
	res(true, "find wens-nogpu.exe", cli)
	stateDir, _ := stateDirectory()
	a := &app{cli: cli, self: self, stateDir: stateDir, busy: map[string]int{}, jobs: map[string]*job{}}
	for _, g := range []string{tray.GroupHost, tray.GroupAI} {
		j, err := newJob()
		if err != nil {
			res(false, "job objects", err.Error())
			writeReport(*report, out.String())
			return 1
		}
		a.jobs[g] = j
	}
	res(true, "job objects", "created")

	// Menu, window, icon and notification.
	n := 0
	walkItems(tray.Build(a.state(), version), func(it tray.Item) {
		if it.ID != 0 && tray.Resolve(it.ID, "x.gguf").Kind != tray.KindNone {
			n++
		}
	})
	res(n == tray.IDExit, "menu", fmt.Sprintf("%d actions", n))
	if err := a.createWindow(); err != nil {
		res(false, "window", err.Error())
	} else {
		a.loadIcon()
		res(a.icon != 0, "icon", fmt.Sprintf("handle %#x", a.icon))
		if err := a.addIcon(); err != nil {
			res(false, "notification icon", err.Error())
		} else {
			a.notify("wens-nogpu self-test", "Running checks...", niifInfo)
			res(true, "notification icon", "added, balloon shown")
		}
		h := menuHandleCount(tray.Build(a.state(), version))
		res(h > 0, "native menu", fmt.Sprintf("%d menus built", h))
	}

	ctx := context.Background()
	runCLI := func(args ...string) (string, string, error) {
		c, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		var so, se bytes.Buffer
		cmd := hiddenCmd(c, cli, args...)
		cmd.Stdout, cmd.Stderr = &so, &se
		err := cmd.Run()
		return so.String(), se.String(), err
	}

	// Status.
	if so, se, err := runCLI(tray.Resolve(tray.IDStatus, "").Args...); err != nil {
		res(false, "Status", tray.LastLogLine(se)+" "+err.Error())
	} else if text, err := tray.StatusText([]byte(so)); err != nil {
		res(false, "Status", err.Error())
	} else {
		res(true, "Status", strings.SplitN(text, "\n", 3)[1])
	}

	// Power plan: switch away from the active plan, then restore it.
	activePlan := func() (igpu.Scheme, error) {
		so, se, err := runCLI("igpu", "status")
		if err != nil {
			return igpu.Scheme{}, fmt.Errorf("%s %v", tray.LastLogLine(se), err)
		}
		var st struct {
			Active igpu.Scheme `json:"active_power_plan"`
		}
		err = json.Unmarshal([]byte(so), &st)
		return st.Active, err
	}
	if before, err := activePlan(); err != nil {
		res(false, "Power plan", err.Error())
	} else if _, err := os.Stat(filepath.Join(stateDir, "power.json")); err == nil {
		skip("Power plan", "a change made earlier is still waiting for Restore; not touched")
	} else {
		id := tray.IDPowerBalanced
		if strings.EqualFold(before.GUID, igpu.SchemeBalanced) {
			id = tray.IDPowerPerformance
		}
		_, se, err := runCLI(tray.Resolve(id, "").Args...)
		mid, _ := activePlan()
		switched := err == nil && !strings.EqualFold(mid.GUID, before.GUID)
		res(switched, "Power plan change", fmt.Sprintf("%s -> %s %s", before.Name, mid.Name, tray.LastLogLine(se)))
		_, se, err = runCLI(tray.Resolve(tray.IDPowerRestore, "").Args...)
		after, _ := activePlan()
		res(err == nil && strings.EqualFold(after.GUID, before.GUID), "Power plan restore", fmt.Sprintf("now %s %s", after.Name, tray.LastLogLine(se)))
	}

	// Remote host: start in the job, check it runs, stop it.
	if so, _, err := runCLI("remote", "host", "status"); err != nil || !strings.Contains(so, `"installed": true`) {
		skip("Remote host", "Sunshine is not installed (wens-nogpu remote host install)")
	} else {
		managedTest(a, tray.Resolve(tray.IDHostStart, ""), 6*time.Second, nil, res)
	}

	// AI server: start with the model, wait for /health, stop it.
	if *model == "" {
		skip("AI server", "no --model given")
	} else if _, err := os.Stat(*model); err != nil {
		res(false, "AI server", err.Error())
	} else {
		url := fmt.Sprintf(tray.ChatURLTemplate, tray.AIPort) + "/health"
		ready := func() bool {
			c := http.Client{Timeout: 2 * time.Second}
			for i := 0; i < 90; i++ {
				if r, err := c.Get(url); err == nil {
					r.Body.Close()
					if r.StatusCode == 200 {
						return true
					}
				}
				time.Sleep(time.Second)
			}
			return false
		}
		managedTest(a, tray.Resolve(tray.IDAIStart, *model), 3*time.Second, ready, res)
	}

	// Start with Windows: turn on, check, put back as it was.
	prev, had := regGetString(runValue)
	want := `"` + self + `"`
	if err := regSetString(runValue, want); err != nil {
		res(false, "Start with Windows on", err.Error())
	} else {
		got, ok := regGetString(runValue)
		res(ok && got == want, "Start with Windows on", got)
	}
	if had {
		regSetString(runValue, prev)
	} else {
		regDelete(runValue)
	}
	got, ok := regGetString(runValue)
	res(ok == had && got == prev, "Start with Windows restore", fmt.Sprintf("entry present=%v", ok))

	if a.hwnd != 0 {
		a.removeIcon()
	}
	fmt.Fprintf(&out, "\n%d passed, %d failed\n", pass, fail)
	writeReport(*report, out.String())
	if fail > 0 {
		return 1
	}
	return 0
}

// managedTest starts act in its job like the menu does, checks it is
// running (and ready, when ready is set), stops it, and checks it is gone.
func managedTest(a *app, act tray.Action, settle time.Duration, ready func() bool, res func(bool, string, string)) {
	j := a.jobs[act.Group]
	logPath := filepath.Join(a.stateDir, "tray-"+act.Group+".log")
	os.MkdirAll(a.stateDir, 0o755)
	lf, err := os.Create(logPath)
	if err != nil {
		res(false, act.Title+" start", err.Error())
		return
	}
	defer lf.Close()
	cmd := hiddenCmd(nil, a.cli, act.Args...)
	cmd.Stdout, cmd.Stderr = lf, lf
	if err := j.start(cmd); err != nil {
		res(false, act.Title+" start", err.Error())
		return
	}
	go cmd.Wait()
	time.Sleep(settle)
	n := j.active()
	logTail := func() string { b, _ := os.ReadFile(logPath); return tray.LastLogLine(string(b)) }
	res(n > 0, act.Title+" start", fmt.Sprintf("%d process(es) in job; %s", n, logTail()))
	if n > 0 && ready != nil {
		res(ready(), act.Title+" ready", fmt.Sprintf(tray.ChatURLTemplate, tray.AIPort)+"/health")
	}
	if err := j.terminate(); err != nil {
		res(false, act.Title+" stop", err.Error())
		return
	}
	time.Sleep(2 * time.Second)
	res(j.active() == 0, act.Title+" stop", fmt.Sprintf("%d process(es) left", j.active()))
}

func walkItems(items []tray.Item, f func(tray.Item)) {
	for _, it := range items {
		f(it)
		walkItems(it.Children, f)
	}
}

// menuHandleCount builds the native menu and counts menus (top + submenus).
func menuHandleCount(items []tray.Item) int {
	h := buildMenu(items)
	defer procDestroyMenu.Call(h)
	if h == 0 {
		return 0
	}
	n := 1
	walkItems(items, func(it tray.Item) {
		if len(it.Children) > 0 {
			n++
		}
	})
	return n
}

func writeReport(path, s string) {
	os.WriteFile(path, []byte(strings.ReplaceAll(s, "\n", "\r\n")), 0o644)
}
