package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// defaultBoltConfig is a launcher.json that Bolt accepts, tested on Windows,
// with close_after_launch and the custom RuneLite JAR turned on. Bolt
// rejects files that leave out selected.user_id or userDetails.
//
// It is written byte for byte (UTF-8 without BOM, one line, no newline),
// except that the placeholder is replaced with the path to RuneLite.jar.
//
//go:embed default-launcher.json
var defaultBoltConfig []byte

const jarPlaceholder = `"{{RUNELITE_JAR}}"`

// boltConfigPath is Bolt's settings file. Bolt keeps its data in
// %APPDATA%\bolt-launcher, and the launcher points APPDATA at .appdata.
func boltConfigPath(l layout) string {
	return filepath.Join(l.appDir, "bolt-launcher", "config", "launcher.json")
}

// createBoltConfig writes the default settings if Bolt has no settings file
// yet: Bolt only writes one itself once a setting is changed. An existing
// file is never touched. created reports whether the file was written.
func createBoltConfig(l layout) (created bool, err error) {
	path := boltConfigPath(l)
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return false, err // exists (nil), or cannot be checked
	}
	out, err := renderBoltConfig(l)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

// renderBoltConfig returns the default settings with the RuneLite.jar path
// in place of the placeholder. Nothing else changes.
func renderBoltConfig(l layout) ([]byte, error) {
	if bytes.Count(defaultBoltConfig, []byte(jarPlaceholder)) != 1 {
		return nil, errors.New("default Bolt settings: RuneLite JAR placeholder missing")
	}
	var jar bytes.Buffer
	enc := json.NewEncoder(&jar)
	enc.SetEscapeHTML(false) // keep & < > in folder names as they are
	if err := enc.Encode(l.runeliteJar); err != nil {
		return nil, err
	}
	out := bytes.Replace(defaultBoltConfig, []byte(jarPlaceholder), bytes.TrimSpace(jar.Bytes()), 1)
	if !json.Valid(out) {
		return nil, errors.New("default Bolt settings are not valid JSON")
	}
	return out, nil
}
