package runtimes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"testing"
)

// TestRealArtifacts installs the actual pinned upstream archives when
// WENS_NOGPU_ARTIFACTS points at a folder containing them (skipped otherwise).
func TestRealArtifacts(t *testing.T) {
	dir := os.Getenv("WENS_NOGPU_ARTIFACTS")
	if dir == "" {
		t.Skip("set WENS_NOGPU_ARTIFACTS to run")
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()
	root := t.TempDir()
	for _, a := range Catalog {
		local := a
		local.URL = srv.URL + "/" + path.Base(a.URL)
		if err := Install(context.Background(), srv.Client(), root, local, t.Logf); err != nil {
			t.Fatalf("%s: %v", a.Name, err)
		}
		if a.ExtractAll {
			main := map[string]string{"magpie": "Magpie.exe", "sunshine": "sunshine.exe", "moonlight": "Moonlight.exe", "llamacpp": "llama-server.exe"}[a.Name]
			if _, err := os.Stat(filepath.Join(Dir(root, a), main)); err != nil {
				t.Fatalf("%s: %s missing", a.Name, main)
			}
		}
		for _, dst := range a.Files {
			if st, err := os.Stat(filepath.Join(Dir(root, a), filepath.FromSlash(dst))); err != nil || st.Size() == 0 {
				t.Fatalf("%s: %s missing", a.Name, dst)
			}
		}
	}
	if _, err := LavapipeICD(root); err != nil {
		t.Fatal(err)
	}
}
