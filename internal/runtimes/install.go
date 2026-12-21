package runtimes

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DefaultRoot returns %LOCALAPPDATA%\wens-nogpu\runtimes (or the OS cache dir).
func DefaultRoot() (string, error) {
	if v := os.Getenv("WENS_NOGPU_HOME"); v != "" {
		return filepath.Join(v, "runtimes"), nil
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, "wens-nogpu", "runtimes"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "wens-nogpu", "runtimes"), nil
}

// Dir is the install directory of one artifact.
func Dir(root string, a Artifact) string { return filepath.Join(root, a.Name+"-"+a.Version) }

// LavapipeICD is the Vulkan loader manifest path for the lavapipe runtime.
func LavapipeICD(root string) (string, error) {
	a, _ := Find("lavapipe")
	p := filepath.Join(Dir(root, a), "x64", "lvp_icd.x86_64.json")
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("lavapipe is not installed (run: wens-nogpu cpurender install): %w", err)
	}
	return p, nil
}

type installedMarker struct {
	Name, Version, URL, SHA256 string
	InstalledAt                string
	Files                      map[string]string // dest -> sha256
}

const markerFile = "installed.json"

// Installed reports whether a verified install of a exists in root.
// Files the application itself creates later (e.g. Magpie's settings) are
// not part of the check; only files recorded at install time are verified.
func Installed(root string, a Artifact) bool {
	b, err := os.ReadFile(filepath.Join(Dir(root, a), markerFile))
	if err != nil {
		return false
	}
	var m installedMarker
	if json.Unmarshal(b, &m) != nil || m.SHA256 != a.SHA256 {
		return false
	}
	for dest, want := range m.Files {
		got, err := fileSHA256(filepath.Join(Dir(root, a), filepath.FromSlash(dest)))
		if err != nil || got != want {
			return false
		}
	}
	return len(m.Files) > 0
}

func fileSHA256(p string) (string, error) {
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

// Progress receives human-readable status lines.
type Progress func(format string, a ...any)

// Install downloads a, verifies its SHA-256, and extracts the selected files.
// An already verified install is left untouched.
func Install(ctx context.Context, client *http.Client, root string, a Artifact, log Progress) error {
	if Installed(root, a) {
		log("%s %s already installed and verified", a.Name, a.Version)
		return nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, a.Name+"-*.download")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	log("downloading %s %s from %s", a.Name, a.Version, a.URL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		tmp.Close()
		return err
	}
	req.Header.Set("User-Agent", "wens-nogpu")
	resp, err := client.Do(req)
	if err != nil {
		tmp.Close()
		return fmt.Errorf("download %s: %w", a.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		tmp.Close()
		return fmt.Errorf("download %s: HTTP %s", a.Name, resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), resp.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", a.Name, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != a.SHA256 {
		return fmt.Errorf("%s: SHA-256 mismatch: got %s want %s (download rejected)", a.Name, got, a.SHA256)
	}
	log("verified %s (%.1f MB, sha256 %s)", a.Name, float64(n)/1e6, got[:16])

	dir := Dir(root, a)
	staging := dir + ".staging"
	os.RemoveAll(staging)
	if err := extract(tmpName, a, staging); err != nil {
		os.RemoveAll(staging)
		return err
	}
	marker := installedMarker{Name: a.Name, Version: a.Version, URL: a.URL, SHA256: a.SHA256,
		InstalledAt: time.Now().UTC().Format(time.RFC3339), Files: map[string]string{}}
	if a.Name == "lavapipe" {
		if err := writeLavapipeICD(filepath.Join(staging, "x64")); err != nil {
			os.RemoveAll(staging)
			return err
		}
	}
	err = filepath.Walk(staging, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(staging, p)
		sum, err := fileSHA256(p)
		if err != nil {
			return err
		}
		marker.Files[filepath.ToSlash(rel)] = sum
		return nil
	})
	if err != nil {
		os.RemoveAll(staging)
		return err
	}
	mb, _ := json.MarshalIndent(marker, "", "  ")
	if err := os.WriteFile(filepath.Join(staging, markerFile), mb, 0o644); err != nil {
		os.RemoveAll(staging)
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		os.RemoveAll(staging)
		return fmt.Errorf("remove old %s install: %w", a.Name, err)
	}
	if err := os.Rename(staging, dir); err != nil {
		os.RemoveAll(staging)
		return err
	}
	log("installed %s %s -> %s", a.Name, a.Version, dir)
	return nil
}

// writeLavapipeICD writes the Vulkan loader manifest; the upstream zip ships
// an empty icd.d directory. library_path is relative to the manifest file.
func writeLavapipeICD(x64Dir string) error {
	icd := map[string]any{
		"file_format_version": "1.0.1",
		"ICD": map[string]any{
			"library_path": ".\\vulkan_lvp.dll",
			"api_version":  "1.4.0",
		},
	}
	b, _ := json.MarshalIndent(icd, "", "  ")
	return os.WriteFile(filepath.Join(x64Dir, "lvp_icd.x86_64.json"), b, 0o644)
}

func safeDest(root, rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("unsafe destination %q", rel)
	}
	return filepath.Join(root, clean), nil
}

func writeEntry(dest string, r io.Reader, limit int64) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("%s exceeds size limit", dest)
	}
	return err
}

const maxEntry = 512 << 20

func extract(archivePath string, a Artifact, staging string) error {
	want := map[string]string{}
	for k, v := range a.Files {
		want[path.Clean(k)] = v
	}
	found := map[string]bool{}
	extracted := 0
	take := func(name string, r io.Reader) error {
		var dst string
		if a.ExtractAll {
			clean := path.Clean(name)
			if a.StripPrefix != "" {
				if !strings.HasPrefix(clean, a.StripPrefix) {
					return nil
				}
				clean = strings.TrimPrefix(clean, a.StripPrefix)
			}
			dst = clean
		} else {
			var ok bool
			if dst, ok = want[path.Clean(name)]; !ok {
				return nil
			}
		}
		full, err := safeDest(staging, dst)
		if err != nil {
			return err
		}
		if err := writeEntry(full, r, maxEntry); err != nil {
			return err
		}
		found[path.Clean(name)] = true
		extracted++
		return nil
	}
	switch a.Format {
	case "zip":
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = take(f.Name, rc)
			rc.Close()
			if err != nil {
				return err
			}
		}
	case "tar.gz":
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		tr := tar.NewReader(gz)
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			if hdr.Typeflag != tar.TypeReg {
				continue
			}
			if err := take(hdr.Name, tr); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported archive format %q", a.Format)
	}
	if a.ExtractAll {
		if extracted == 0 {
			return fmt.Errorf("%s: archive contained no files", a.Name)
		}
		return nil
	}
	for k := range want {
		if !found[k] {
			return fmt.Errorf("%s: archive is missing %s", a.Name, k)
		}
	}
	return nil
}
