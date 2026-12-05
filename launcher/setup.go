package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	boltURL     = "https://bolt.adamcake.com/Bolt-Windows.zip"
	runeliteURL = "https://github.com/runelite/launcher/releases/download/2.8.1/RuneLite.jar"
)

// ensureJRE unpacks the Java runtime embedded in the launcher into jre\,
// unless that same runtime is already there.
func ensureJRE(l layout) error {
	if len(jreZip) == 0 {
		// Build without an embedded runtime: use whatever is in jre\.
		if isFile(l.javaw) {
			return nil
		}
		return fmt.Errorf("Java was not found at\n%s\n\nThis launcher was built without a bundled Java runtime.", l.javaw)
	}

	sum := sha256.Sum256(jreZip)
	id := hex.EncodeToString(sum[:8])
	idFile := filepath.Join(l.jre, ".bundle-id")
	if got, err := os.ReadFile(idFile); err == nil && string(got) == id && isFile(l.javaw) {
		return nil
	}

	busy("Java", "unpacking the bundled Java...")
	zr, err := zip.NewReader(bytes.NewReader(jreZip), int64(len(jreZip)))
	if err != nil {
		return fmt.Errorf("bundled Java runtime is damaged: %w", err)
	}
	tmp := l.jre + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := extractZip(zr.File, tmp); err != nil {
		os.RemoveAll(tmp)
		return fmt.Errorf("unpacking Java runtime: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".bundle-id"), []byte(id), 0o644); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := replaceDir(tmp, l.jre, "Close RuneLite and Bolt, then try again."); err != nil {
		return err
	}
	ok("Java", "unpacked")
	return nil
}

// ensureBolt downloads the official Bolt Windows build into bolt\ if it is
// not there yet.
func ensureBolt(l layout) error {
	if isFile(l.boltExe) {
		ok("Bolt", "ready")
		return nil
	}
	busy("Bolt", "downloading")
	more("%s", boltURL)
	if err := os.MkdirAll(l.appDir, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(l.appDir, "Bolt-Windows.zip")
	if err := download(boltURL, zipPath, "Bolt-Windows.zip"); err != nil {
		return fmt.Errorf("downloading Bolt from\n%s\n\n%w", boltURL, err)
	}
	defer os.Remove(zipPath)

	busy("Bolt", "unpacking...")
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("the Bolt download is not a valid zip: %w", err)
	}
	tmp := l.boltDir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		zr.Close()
		return err
	}
	err = extractZip(zr.File, tmp)
	zr.Close()
	if err == nil && !isFile(filepath.Join(tmp, "bolt.exe")) {
		err = errors.New("bolt.exe is not in the downloaded zip")
	}
	if err != nil {
		os.RemoveAll(tmp)
		return fmt.Errorf("unpacking Bolt: %w", err)
	}
	if err := replaceDir(tmp, l.boltDir, "Close Bolt, then try again."); err != nil {
		return err
	}
	ok("Bolt", "downloaded")
	return nil
}

// ensureRuneLite downloads the RuneLite launcher into runelite\ if it is not
// there yet. Bolt's settings point at it as the custom RuneLite JAR.
func ensureRuneLite(l layout) error {
	if isFile(l.runeliteJar) {
		ok("RuneLite", "ready")
		return nil
	}
	busy("RuneLite", "downloading")
	more("%s", runeliteURL)
	if err := os.MkdirAll(l.runeliteDir, 0o755); err != nil {
		return err
	}
	if err := download(runeliteURL, l.runeliteJar, "RuneLite.jar"); err != nil {
		return fmt.Errorf("downloading RuneLite from\n%s\n\n%w", runeliteURL, err)
	}
	ok("RuneLite", "downloaded")
	return nil
}

var httpClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	},
}

// download fetches url into dst. It writes dst.part and renames it only when
// complete, so an interrupted download never leaves a broken file behind.
func download(url, dst, label string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", appName)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server answered %s", resp.Status)
	}

	part := dst + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	p := &progress{label: label, total: resp.ContentLength, lastPct: -1}
	_, err = io.Copy(f, io.TeeReader(resp.Body, p))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	say("%s", clearLine())
	if err == nil && resp.ContentLength > 0 && p.n != resp.ContentLength {
		err = fmt.Errorf("download incomplete: got %d of %d bytes", p.n, resp.ContentLength)
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	os.Remove(dst)
	return os.Rename(part, dst)
}

type progress struct {
	label   string
	total   int64
	n       int64
	lastPct int64
	lastMB  int64
}

func (p *progress) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	mb := p.n >> 20
	if p.total > 0 {
		if pct := p.n * 100 / p.total; pct != p.lastPct {
			p.lastPct = pct
			say("\r%s%s %3d%%  %d / %d MB%s", detailIndent, bar(pct), pct, mb, p.total>>20, clearEOL())
		}
	} else if mb != p.lastMB {
		p.lastMB = mb
		say("\r%s%d MB%s", detailIndent, mb, clearEOL())
	}
	return len(b), nil
}

// extractZip unpacks files into dst. Entry names are cleaned so nothing can be
// written outside dst.
func extractZip(files []*zip.File, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		clean := strings.TrimPrefix(path.Clean("/"+name), "/")
		if clean == "" {
			continue
		}
		rel := filepath.FromSlash(clean)
		if !filepath.IsLocal(rel) {
			return fmt.Errorf("unsafe path in archive: %q", f.Name)
		}
		target := filepath.Join(dst, rel)

		if strings.HasSuffix(name, "/") || f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue // symlinks and other special entries are not needed
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extractFile(f, target); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func extractFile(f *zip.File, target string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

// replaceDir puts the finished directory tmp in place of dst.
func replaceDir(tmp, dst, inUseHint string) error {
	if err := os.RemoveAll(dst); err != nil {
		os.RemoveAll(tmp)
		return fmt.Errorf("could not replace %s:\n%w\n\n%s", dst, err, inUseHint)
	}
	return os.Rename(tmp, dst)
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
