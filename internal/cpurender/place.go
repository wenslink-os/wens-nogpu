package cpurender

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// ManifestName is written next to the game executable and records every file
// wens-nogpu placed, so the change can be undone exactly.
const ManifestName = ".wens-nogpu-manifest.json"

const backupSuffix = ".wens-nogpu-bak"

type PlacedFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Backup string `json:"backup,omitempty"` // original file renamed to this, if any
}

type Manifest struct {
	Tool     string       `json:"tool"`
	API      API          `json:"api"`
	PlacedAt string       `json:"placed_at"`
	Files    []PlacedFile `json:"files"`
}

func sha256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".wens-nogpu-tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// ReadManifest loads the manifest in gameDir; it returns (nil, nil) if none.
func ReadManifest(gameDir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(gameDir, ManifestName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("corrupt %s: %w", ManifestName, err)
	}
	return &m, nil
}

func writeManifest(gameDir string, m *Manifest) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	tmp := filepath.Join(gameDir, ManifestName+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(gameDir, ManifestName))
}

// Place copies srcFiles (name -> source path) into gameDir. Existing files are
// renamed to *.wens-nogpu-bak first. If a manifest already exists for the same
// API and the placed files are unchanged, Place is a no-op. On any error the
// files placed so far are rolled back.
func Place(gameDir string, api API, srcFiles map[string]string, tool string) (*Manifest, error) {
	if old, err := ReadManifest(gameDir); err != nil {
		return nil, err
	} else if old != nil {
		if old.API == api && placedIntact(gameDir, old) {
			return old, nil
		}
		return nil, fmt.Errorf("%s already has a wens-nogpu setup for %s: run 'wens-nogpu cpurender restore' first", gameDir, old.API)
	}
	m := &Manifest{Tool: tool, API: api, PlacedAt: time.Now().UTC().Format(time.RFC3339)}
	rollback := func() { _ = undo(gameDir, m) }
	for name, src := range srcFiles {
		dst := filepath.Join(gameDir, name)
		pf := PlacedFile{Name: name}
		if _, err := os.Stat(dst); err == nil {
			pf.Backup = name + backupSuffix
			if _, err := os.Stat(filepath.Join(gameDir, pf.Backup)); err == nil {
				rollback()
				return nil, fmt.Errorf("stale backup %s exists; resolve it manually", pf.Backup)
			}
			if err := os.Rename(dst, filepath.Join(gameDir, pf.Backup)); err != nil {
				rollback()
				return nil, fmt.Errorf("back up %s: %w", name, err)
			}
		}
		m.Files = append(m.Files, pf)
		if err := copyFile(src, dst); err != nil {
			rollback()
			return nil, fmt.Errorf("place %s: %w (is the folder writable? games under Program Files need an Administrator terminal)", name, err)
		}
		sum, err := sha256File(dst)
		if err != nil {
			rollback()
			return nil, err
		}
		m.Files[len(m.Files)-1].SHA256 = sum
	}
	if err := writeManifest(gameDir, m); err != nil {
		rollback()
		return nil, err
	}
	return m, nil
}

func placedIntact(gameDir string, m *Manifest) bool {
	for _, f := range m.Files {
		if sum, err := sha256File(filepath.Join(gameDir, f.Name)); err != nil || sum != f.SHA256 {
			return false
		}
	}
	return true
}

// undo removes placed files whose hash still matches and restores backups.
// Files changed since placement (e.g. by a game update) are left in place
// and reported.
func undo(gameDir string, m *Manifest) error {
	var errs []error
	for _, f := range m.Files {
		dst := filepath.Join(gameDir, f.Name)
		if f.SHA256 != "" {
			sum, err := sha256File(dst)
			switch {
			case errors.Is(err, os.ErrNotExist):
			case err != nil:
				errs = append(errs, err)
				continue
			case sum != f.SHA256:
				errs = append(errs, fmt.Errorf("%s changed since placement; left untouched", f.Name))
				continue
			default:
				if err := os.Remove(dst); err != nil {
					errs = append(errs, fmt.Errorf("remove %s: %w (close the game first)", f.Name, err))
					continue
				}
			}
		}
		if f.Backup != "" {
			if err := os.Rename(filepath.Join(gameDir, f.Backup), dst); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("restore %s: %w", f.Name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// Restore undoes Place for gameDir and deletes the manifest when everything
// was restored.
func Restore(gameDir string) (*Manifest, error) {
	m, err := ReadManifest(gameDir)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("no wens-nogpu setup found in %s", gameDir)
	}
	if err := undo(gameDir, m); err != nil {
		return m, err
	}
	return m, os.Remove(filepath.Join(gameDir, ManifestName))
}
