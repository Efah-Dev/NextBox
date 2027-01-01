//go:build windows

package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Dir is where the service is installed: "%ProgramFiles%\NextBox Service".
func Dir() string {
	pf, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil || pf == "" {
		pf = os.Getenv("ProgramFiles")
	}
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, DirName)
}

// state is what the service remembers, in Dir()\service.json: the users who
// installed it (they may use it) and, per user, the program to start at
// logon.
type state struct {
	Version string           `json:"version"`
	Users   map[string]*user `json:"users"` // by SID
}

type user struct {
	Autostart string `json:"autostart,omitempty"`
}

func statePath(dir string) string { return filepath.Join(dir, "service.json") }

func loadState(dir string) *state {
	st := &state{Users: map[string]*user{}}
	if b, err := os.ReadFile(statePath(dir)); err == nil {
		json.Unmarshal(b, st)
	}
	if st.Users == nil {
		st.Users = map[string]*user{}
	}
	return st
}

func (st *state) save(dir string) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := statePath(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, statePath(dir))
}

// pipeSDDL lets the system, administrators and the given users use the pipe,
// and nobody over the network.
func pipeSDDL(sids []string) string {
	var b strings.Builder
	b.WriteString("D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)")
	for _, s := range sids {
		if _, err := windows.StringToSid(s); err == nil {
			b.WriteString("(A;;GRGW;;;" + s + ")")
		}
	}
	return b.String()
}

// FilesHash is one SHA-256 over the files of Files that are in dir, each
// with its name and size: the service and the core with the libraries the
// core loads. A folder that lacks one of them, or has another one, gives
// another digest. "" when the core itself cannot be read.
func FilesHash(dir string) string {
	h := sha256.New()
	for _, name := range Files {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			if name == CoreName {
				return ""
			}
			continue
		}
		fi, err := f.Stat()
		if err == nil {
			// (with the size: what ends one file cannot pass for the start of the next)
			fmt.Fprintf(h, "%s\x00%d\x00", name, fi.Size())
			_, err = io.Copy(h, f)
		}
		f.Close()
		if err != nil {
			return ""
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// SameFiles reports whether a service that told digest (Status.CoreHash) has
// the files of dir. One that told none is not known to have them and counts
// as having others; so does a service from before this digest, which told the
// core's alone, until it is updated once.
func SameFiles(digest, dir string) bool {
	return digest != "" && digest == FilesHash(dir)
}

// tokenSID is the user a token belongs to.
func tokenSID(t windows.Token) (string, error) {
	u, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// CurrentUserSID is the user this program runs as.
func CurrentUserSID() (string, error) {
	return tokenSID(windows.GetCurrentProcessToken())
}
