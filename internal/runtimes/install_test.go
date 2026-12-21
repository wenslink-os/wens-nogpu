package runtimes

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

func tgzBytes(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func serve(t *testing.T, body []byte) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	t.Cleanup(srv.Close)
	return srv
}

func TestInstallZipAndICD(t *testing.T) {
	body := zipBytes(t, map[string]string{"bin/vulkan_lvp.dll": "LVP", "lib/vulkan_lvp.lib": "x"})
	srv := serve(t, body)
	a := Artifact{Name: "lavapipe", Version: "test", URL: srv.URL, SHA256: sum(body), Format: "zip",
		Files: map[string]string{"bin/vulkan_lvp.dll": "x64/vulkan_lvp.dll"}}
	root := t.TempDir()
	logs := []string{}
	log := func(f string, a ...any) { logs = append(logs, f) }
	if err := Install(context.Background(), srv.Client(), root, a, log); err != nil {
		t.Fatal(err)
	}
	if !Installed(root, a) {
		t.Fatal("not marked installed")
	}
	b, err := os.ReadFile(filepath.Join(Dir(root, a), "x64", "lvp_icd.x86_64.json"))
	if err != nil {
		t.Fatal(err)
	}
	var icd struct {
		ICD struct {
			LibraryPath string `json:"library_path"`
		} `json:"ICD"`
	}
	if json.Unmarshal(b, &icd) != nil || icd.ICD.LibraryPath != `.\vulkan_lvp.dll` {
		t.Fatalf("icd: %s", b)
	}
	// second install is a verified no-op
	if err := Install(context.Background(), srv.Client(), root, a, log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs[len(logs)-1], "already installed") {
		t.Fatalf("logs: %v", logs)
	}
	// tampering invalidates the install
	os.WriteFile(filepath.Join(Dir(root, a), "x64", "vulkan_lvp.dll"), []byte("evil"), 0o644)
	if Installed(root, a) {
		t.Fatal("tampered install reported as installed")
	}
}

func TestInstallTarGz(t *testing.T) {
	body := tgzBytes(t, map[string]string{"dxvk/x64/d3d11.dll": "D3D11", "dxvk/x64/dxgi.dll": "DXGI"})
	srv := serve(t, body)
	a := Artifact{Name: "dxvk", Version: "t", URL: srv.URL, SHA256: sum(body), Format: "tar.gz",
		Files: map[string]string{"dxvk/x64/d3d11.dll": "x64/d3d11.dll", "dxvk/x64/dxgi.dll": "x64/dxgi.dll"}}
	root := t.TempDir()
	if err := Install(context.Background(), srv.Client(), root, a, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(Dir(root, a), "x64", "dxgi.dll"))
	if string(b) != "DXGI" {
		t.Fatalf("content %q", b)
	}
}

func TestInstallRejectsBadHashAndMissingFile(t *testing.T) {
	body := zipBytes(t, map[string]string{"bin/a.dll": "A"})
	srv := serve(t, body)
	root := t.TempDir()
	bad := Artifact{Name: "x", Version: "1", URL: srv.URL, SHA256: strings.Repeat("0", 64), Format: "zip",
		Files: map[string]string{"bin/a.dll": "a.dll"}}
	if err := Install(context.Background(), srv.Client(), root, bad, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("expected hash mismatch, got %v", err)
	}
	missing := Artifact{Name: "y", Version: "1", URL: srv.URL, SHA256: sum(body), Format: "zip",
		Files: map[string]string{"bin/b.dll": "b.dll"}}
	if err := Install(context.Background(), srv.Client(), root, missing, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected missing file, got %v", err)
	}
	if _, err := os.Stat(Dir(root, missing)); !os.IsNotExist(err) {
		t.Fatal("failed install left a directory behind")
	}
}

func TestSafeDest(t *testing.T) {
	if _, err := safeDest("/r", "../evil"); err == nil {
		t.Fatal("path traversal accepted")
	}
}

func TestCatalogPinned(t *testing.T) {
	for _, a := range Catalog {
		if len(a.SHA256) != 64 || !strings.HasPrefix(a.URL, "https://github.com/") || (len(a.Files) == 0 && !a.ExtractAll) || a.Group == "" {
			t.Errorf("bad catalog entry %+v", a)
		}
	}
}

func TestInstallExtractAll(t *testing.T) {
	body := zipBytes(t, map[string]string{"Magpie.exe": "M", "effects/FSR/FSR_EASU.hlsl": "E", "../evil": "x"})
	srv := serve(t, body)
	a := Artifact{Name: "magpie", Version: "t", URL: srv.URL, SHA256: sum(body), Format: "zip", ExtractAll: true}
	root := t.TempDir()
	if err := Install(context.Background(), srv.Client(), root, a, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
	body = zipBytes(t, map[string]string{"Magpie.exe": "M", "effects/FSR/FSR_EASU.hlsl": "E"})
	srv2 := serve(t, body)
	a.URL, a.SHA256 = srv2.URL, sum(body)
	if err := Install(context.Background(), srv2.Client(), root, a, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(Dir(root, a), "effects", "FSR", "FSR_EASU.hlsl")); string(b) != "E" {
		t.Fatalf("nested file: %q", b)
	}
	if !Installed(root, a) {
		t.Fatal("not installed")
	}
}
