package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultBoltConfigFormat(t *testing.T) {
	out, err := renderBoltConfig(newLayout(`D:\Games & Co\jof`))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(out, []byte("\xef\xbb\xbf")) {
		t.Error("has a UTF-8 BOM")
	}
	if bytes.ContainsAny(out, "\r\n") {
		t.Error("contains line breaks")
	}
	var cfg struct {
		CloseAfterLaunch bool                      `json:"close_after_launch"`
		UseCustomJar     bool                      `json:"runelite_use_custom_jar"`
		CustomJar        string                    `json:"runelite_custom_jar"`
		Selected         map[string]*string        `json:"selected"`
		UserDetails      map[string]map[string]any `json:"userDetails"`
	}
	if err := json.Unmarshal(out, &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.CloseAfterLaunch || !cfg.UseCustomJar {
		t.Error("close_after_launch and runelite_use_custom_jar must be on")
	}
	if want := newLayout(`D:\Games & Co\jof`).runeliteJar; cfg.CustomJar != want {
		t.Errorf("runelite_custom_jar = %q, want %q", cfg.CustomJar, want)
	}
	if strings.Contains(string(out), `\u0026`) {
		t.Error("& in the path was escaped")
	}
	if cfg.Selected["user_id"] == nil {
		t.Error("selected.user_id missing: Bolt rejects the file without it")
	}
	if len(cfg.UserDetails) == 0 {
		t.Error("userDetails empty: Bolt rejects the file without an entry")
	}
	// Only the placeholder may differ from the tested file.
	before, after, _ := strings.Cut(string(defaultBoltConfig), jarPlaceholder)
	if !strings.HasPrefix(string(out), before) || !strings.HasSuffix(string(out), after) {
		t.Error("more than the JAR path changed")
	}
}

func TestCreateBoltConfigFirstRun(t *testing.T) {
	l := newLayout(t.TempDir())
	if created, err := createBoltConfig(l); err != nil || !created {
		t.Fatal(created, err)
	}
	got, err := os.ReadFile(boltConfigPath(l))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := renderBoltConfig(l)
	if !bytes.Equal(got, want) {
		t.Errorf("written file differs:\n%s", got)
	}
	if _, err := os.Stat(boltConfigPath(l) + ".tmp"); err == nil {
		t.Error("temporary file left behind")
	}
}

func TestCreateBoltConfigLeavesExistingFile(t *testing.T) {
	l := newLayout(t.TempDir())
	path := boltConfigPath(l)
	os.MkdirAll(filepath.Dir(path), 0o755)
	existing := []byte(`{"use_dark_theme":false}`)
	os.WriteFile(path, existing, 0o644)

	if created, err := createBoltConfig(l); err != nil || created {
		t.Fatal(created, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, existing) {
		t.Errorf("existing settings were changed: %s", got)
	}
}
