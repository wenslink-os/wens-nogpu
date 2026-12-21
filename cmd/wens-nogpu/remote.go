package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/remote"
	"github.com/wenslink-os/wens-nogpu/internal/runtimes"
)

func startDetached(exe string) (int, error) {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	detachAttrs(cmd)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

func cmdRemote(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return usageError{"remote needs: host, client, net or wake"}
	}
	log := logf(stderr)
	root, err := runtimes.DefaultRoot()
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Minute}
	sub := ""
	if len(args) > 1 {
		sub = args[1]
	}
	app := func(name, exeName string) (runtimes.Artifact, string) {
		a, _ := runtimes.Find(name)
		return a, filepath.Join(runtimes.Dir(root, a), exeName)
	}

	switch args[0] {
	case "host":
		a, exe := app("sunshine", "sunshine.exe")
		switch sub {
		case "install":
			return runtimes.Install(ctx, client, root, a, log)
		case "run":
			if !runtimes.Installed(root, a) {
				return fmt.Errorf("Sunshine is not installed: run 'wens-nogpu remote host install'")
			}
			pid, err := startDetached(exe)
			if err != nil {
				return fmt.Errorf("start Sunshine: %w", err)
			}
			log("Sunshine %s started in its own window (pid %d); keep that window open", a.Version, pid)
			fmt.Fprintln(stdout, `Sunshine tests the video encoders first: its ports open after about 30 seconds.
Next steps on this (GPU) PC:
  1. Open https://localhost:47990 and create the Sunshine username and password (first run only).
  2. Allow Sunshine through Windows Firewall when asked (Private networks).
  3. On the low-spec PC: wens-nogpu remote client run, add this PC by its IP, and enter the PIN shown by Moonlight at https://localhost:47990 > PIN.
Your IPv4 addresses:`)
			for _, ip := range remote.LocalIPv4() {
				fmt.Fprintln(stdout, "  "+ip)
			}
			return nil
		case "status":
			ports := remote.CheckLocalPorts(ctx, "127.0.0.1")
			running := false
			for _, p := range ports {
				running = running || p.Open
			}
			hint := "Sunshine is answering"
			if !running {
				hint = "no Sunshine port is open: it is not running, or still starting (allow ~30 s after 'remote host run')"
			}
			return writeJSON(map[string]any{
				"hint":      hint,
				"installed": runtimes.Installed(root, a),
				"ports":     ports,
				"ipv4":      remote.LocalIPv4(),
			}, "", false, stdout)
		}
		return usageError{"remote host needs: install, run or status"}

	case "client":
		a, exe := app("moonlight", "Moonlight.exe")
		switch sub {
		case "install":
			return runtimes.Install(ctx, client, root, a, log)
		case "run":
			if !runtimes.Installed(root, a) {
				return fmt.Errorf("Moonlight is not installed: run 'wens-nogpu remote client install'")
			}
			pid, err := startDetached(exe)
			if err != nil {
				return fmt.Errorf("start Moonlight: %w", err)
			}
			log("Moonlight %s started (pid %d); use the settings suggested by 'wens-nogpu remote net test'", a.Version, pid)
			return nil
		}
		return usageError{"remote client needs: install or run"}

	case "net":
		fs := newFlags("net")
		port := fs.Int("port", remote.DefaultPort, "TCP port")
		pings := fs.Int("pings", 50, "latency samples (5-1000)")
		secs := fs.Int("seconds", 5, "throughput test duration (1-30)")
		if len(args) < 2 {
			return usageError{"remote net needs: serve or test HOST"}
		}
		if err := fs.Parse(args[2:]); err != nil {
			return usageError{err.Error()}
		}
		switch sub {
		case "serve":
			for _, ip := range remote.LocalIPv4() {
				log("this PC: %s", ip)
			}
			return remote.Serve(ctx, net.JoinHostPort("", strconv.Itoa(*port)), log)
		case "test":
			if fs.NArg() != 1 {
				return usageError{"remote net test needs the host's IP address"}
			}
			addr := net.JoinHostPort(fs.Arg(0), strconv.Itoa(*port))
			log("measuring %s: %d pings, then %ds throughput", addr, *pings, *secs)
			r, err := remote.Measure(ctx, addr, *pings, *secs)
			if err != nil {
				return err
			}
			return writeJSON(r, "", false, stdout)
		}
		return usageError{"remote net needs: serve or test HOST"}

	case "wake":
		fs := newFlags("wake")
		bcast := fs.String("broadcast", "255.255.255.255", "broadcast address")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		if fs.NArg() != 1 {
			return usageError{"remote wake needs the host's MAC address"}
		}
		if err := remote.Wake(fs.Arg(0), *bcast); err != nil {
			return err
		}
		log("Wake-on-LAN packet sent to %s via %s:9 (Wake-on-LAN must be enabled in the host's BIOS and network adapter)", fs.Arg(0), *bcast)
		return nil
	}
	return usageError{fmt.Sprintf("unknown remote subcommand %q", args[0])}
}
