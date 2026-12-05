package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractZipStaysInside(t *testing.T) {
	data := zipOf(t, map[string]string{
		"bolt.exe":          "exe",
		`locales\en-US.pak`: "pak",
		"./bin/javaw.exe":   "java",
		"../../escape.txt":  "x",
		"/abs.txt":          "y",
	})
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	parent := t.TempDir()
	dst := filepath.Join(parent, "out")
	if err := extractZip(zr.File, dst); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		"bolt.exe": "exe", "locales/en-US.pak": "pak", "bin/javaw.exe": "java",
		"escape.txt": "x", "abs.txt": "y",
	} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v", rel, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(parent, "escape.txt")); err == nil {
		t.Error("entry escaped the destination folder")
	}
}

func TestEnsureJRE(t *testing.T) {
	l := newLayout(t.TempDir())
	jreZip = zipOf(t, map[string]string{"bin/javaw.exe": "v1"})
	defer func() { jreZip = nil }()

	if err := ensureJRE(l); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(l.javaw); string(b) != "v1" {
		t.Fatalf("javaw = %q", b)
	}
	// Same bundle again: left alone.
	os.WriteFile(filepath.Join(l.jre, "marker"), nil, 0o644)
	if err := ensureJRE(l); err != nil || !isFile(filepath.Join(l.jre, "marker")) {
		t.Fatal("unchanged runtime was unpacked again")
	}
	// New bundle: replaced.
	jreZip = zipOf(t, map[string]string{"bin/javaw.exe": "v2"})
	if err := ensureJRE(l); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(l.javaw); string(b) != "v2" || isFile(filepath.Join(l.jre, "marker")) {
		t.Fatal("changed runtime was not replaced")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("hello"))
	}))
	defer srv.Close()
	dir := t.TempDir()

	dst := filepath.Join(dir, "f")
	if err := download(srv.URL+"/ok", dst, "f"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
	if err := download(srv.URL+"/missing", filepath.Join(dir, "g"), "g"); err == nil {
		t.Fatal("404 should fail")
	}
	if isFile(filepath.Join(dir, "g")) || isFile(filepath.Join(dir, "g.part")) {
		t.Fatal("failed download left a file behind")
	}
}
