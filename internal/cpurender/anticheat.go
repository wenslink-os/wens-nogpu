package cpurender

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// anticheatMarkers are file or directory names shipped by kernel or
// user-mode anti-cheat systems. Replacing graphics DLLs next to such games
// can trigger account bans, so the CPU renderer refuses to touch them.
var anticheatMarkers = []string{
	"easyanticheat", "easyanticheat_eos", "battleye", "beservice", "beclient",
	"vgk.sys", "vanguard", "xigncode", "gameguard", "nprotect", "punkbuster",
	"pnkbstra", "faceit", "eaanticheat", "anticheatexpert", "ace-base", "mhyprot",
	"equ8", "ricochet",
}

// FindAntiCheat searches dir (to depth 3) and returns the first anti-cheat
// marker found, or "" if none.
func FindAntiCheat(dir string) (string, error) {
	base := strings.Count(filepath.Clean(dir), string(os.PathSeparator))
	var hit string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() && strings.Count(filepath.Clean(p), string(os.PathSeparator))-base > 3 {
			return fs.SkipDir
		}
		name := strings.ToLower(d.Name())
		for _, m := range anticheatMarkers {
			if name == m || strings.HasPrefix(name, m+".") || (d.IsDir() && strings.HasPrefix(name, m)) {
				hit = p
				return fs.SkipAll
			}
		}
		return nil
	})
	return hit, err
}
