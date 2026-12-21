package cpurender

import (
	"context"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// MergeEnv overlays extra variables on base (KEY=VALUE list), replacing
// existing keys case-insensitively as Windows does.
func MergeEnv(base []string, extra map[string]string) []string {
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		k := kv
		if i := strings.IndexByte(kv, '='); i > 0 {
			k = kv[:i]
		}
		replaced := false
		for ek := range extra {
			if strings.EqualFold(ek, k) {
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, kv)
		}
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+extra[k])
	}
	return out
}

// Launch starts exe in its own folder with the plan's environment and waits
// for it to exit.
func Launch(ctx context.Context, p *Plan, exe string, args []string) error {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = p.GameDir
	cmd.Env = MergeEnv(os.Environ(), p.Env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
