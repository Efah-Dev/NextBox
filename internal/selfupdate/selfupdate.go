// Package selfupdate replaces NextBox's files with those of a downloaded
// release. A running program cannot overwrite itself, so NextBox copies its
// executable out of its folder and starts the copy with --apply-update; the
// copy waits for NextBox to exit, then:
//
//  1. unpacks the release into update\staging,
//  2. moves every file it replaces into update\backup (config\ is never
//     touched) and puts the new one in its place,
//  3. starts the new NextBox with --updated=<old version>,
//  4. waits for it to write update\started; when it exits before that, the
//     old files are put back and the old NextBox started with
//     --update-failed.
//
// The new NextBox removes update\ (backup, staging, the zip) once it has
// started (Cleanup). Everything is logged to update\update.log.
package selfupdate

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Dir is the folder updates are kept in, inside the install folder.
func Dir(installDir string) string { return filepath.Join(installDir, "update") }

// StartedMarker is written by the new NextBox once it is up.
func StartedMarker(installDir string) string { return filepath.Join(Dir(installDir), "started") }

// Apply does steps 1–4 (see the package comment) and returns when done.
// waitExit waits for the old NextBox to exit; launch starts exe with args
// and returns a function that waits for it to exit.
func Apply(zipPath, installDir, oldVersion string, waitExit func(), launch func(exe string, args ...string) (func(), error)) error {
	up := Dir(installDir)
	if f, err := os.OpenFile(filepath.Join(up, "update.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		defer f.Close()
		log.SetOutput(f)
	}
	log.Printf("update from %s: %s → %s", oldVersion, zipPath, installDir)
	waitExit()

	staging := filepath.Join(up, "staging")
	backup := filepath.Join(up, "backup")
	os.RemoveAll(staging)
	os.RemoveAll(backup)
	files, err := unzip(zipPath, staging)
	if err != nil {
		log.Println("unpack:", err)
		return err
	}
	var moved []string // replaced so far, for a rollback
	restore := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			rel := moved[i]
			os.Remove(filepath.Join(installDir, rel))
			if _, err := os.Stat(filepath.Join(backup, rel)); err == nil {
				os.Rename(filepath.Join(backup, rel), filepath.Join(installDir, rel))
			}
		}
	}
	for _, rel := range files {
		dst := filepath.Join(installDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			restore()
			return err
		}
		if _, err := os.Stat(dst); err == nil {
			os.MkdirAll(filepath.Dir(filepath.Join(backup, rel)), 0o755)
			if err := retry(func() error { return os.Rename(dst, filepath.Join(backup, rel)) }); err != nil {
				log.Println("back up", rel+":", err)
				restore()
				return fmt.Errorf("%s: %w", rel, err)
			}
		}
		moved = append(moved, rel)
		if err := retry(func() error { return os.Rename(filepath.Join(staging, rel), dst) }); err != nil {
			log.Println("replace", rel+":", err)
			restore()
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	os.RemoveAll(staging)
	log.Printf("replaced %d files", len(files))

	exe := filepath.Join(installDir, "NextBox.exe")
	os.Remove(StartedMarker(installDir))
	wait, err := launch(exe, "--updated="+oldVersion)
	if err != nil {
		log.Println("start new version:", err)
		restore()
		launch(exe, "--update-failed")
		return err
	}
	exited := make(chan struct{})
	go func() { wait(); close(exited) }()
	deadline := time.After(45 * time.Second)
	for {
		if _, err := os.Stat(StartedMarker(installDir)); err == nil {
			log.Println("new version started")
			return nil
		}
		select {
		case <-exited:
			log.Println("new version exited before it started: rolling back")
			restore()
			launch(exe, "--update-failed")
			return errors.New("the new version did not start")
		case <-deadline:
			log.Println("no start marker after 45 s; keeping the new version")
			return nil
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// Cleanup removes what an update left in the install folder (called by the
// new NextBox once it has started) and the updater copies in tmp.
func Cleanup(installDir string) {
	os.RemoveAll(Dir(installDir))
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "NextBox-updater-*"))
	for _, m := range matches {
		os.RemoveAll(m)
	}
}

// Launch starts the updater: a copy of exe in a folder of its own under tmp,
// so the install folder can be replaced. It returns once the copy runs.
func Launch(exe, zipPath, installDir, oldVersion string, pid int) error {
	dir, err := os.MkdirTemp("", "NextBox-updater-*")
	if err != nil {
		return err
	}
	copyExe := filepath.Join(dir, "NextBox-updater.exe")
	if err := copyFile(exe, copyExe); err != nil {
		return err
	}
	cmd := exec.Command(copyExe, "--apply-update="+zipPath, "--install-dir="+installDir, "--old-version="+oldVersion, fmt.Sprintf("--wait-parent=%d", pid))
	cmd.Dir = dir
	return cmd.Start()
}

// unzip unpacks a release zip into dest, dropping its top folder
// ("NextBox-v2.6.0-windows-amd64/"), and returns the files' paths. config\
// is never unpacked.
func unzip(src, dest string) ([]string, error) {
	r, err := zip.OpenReader(src)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	prefix := ""
	if len(r.File) > 0 {
		if first, _, ok := strings.Cut(r.File[0].Name, "/"); ok && strings.HasPrefix(first, "NextBox") {
			prefix = first + "/"
		}
	}
	var files []string
	for _, f := range r.File {
		name := strings.TrimPrefix(f.Name, prefix)
		// the file system does not tell "Config" from "config": neither is unpacked
		if name == "" || strings.HasSuffix(name, "/") || strings.HasPrefix(strings.ToLower(name), "config/") {
			continue
		}
		rel := filepath.FromSlash(name)
		if !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("unsafe path in update: %s", f.Name)
		}
		out := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		w, err := os.Create(out)
		if err == nil {
			_, err = io.Copy(w, rc)
			if cerr := w.Close(); err == nil {
				err = cerr
			}
		}
		rc.Close()
		if err != nil {
			return nil, err
		}
		files = append(files, rel)
	}
	if !contains(files, "NextBox.exe") {
		return nil, errors.New("the update has no NextBox.exe")
	}
	return files, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// retry tries f for a few seconds: files of the old NextBox (and its core)
// can stay locked for a moment after it exits.
func retry(f func() error) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = f(); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Start is the launch function of Apply for real programs.
func Start(exe string, args ...string) (func(), error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() { cmd.Wait() }, nil
}
