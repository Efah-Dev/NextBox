package app

// The background picture of the window (设置 → 外观 → 背景图片): a copy of
// the chosen file in the data folder (Settings.Background holds its name),
// which the interface loads from there; the cards over it turn see-through.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// maxBackground caps the size of a background picture (the page decodes it).
const maxBackground = 30 << 20

// backgroundName is the form of the copies: background-<unix seconds>.<ext>.
var backgroundName = regexp.MustCompile(`^background-\d+\.(png|jpg|jpeg|webp|gif|bmp)$`)

// SetBackgroundFrom copies the picture at path into the data folder and
// returns the copy's name for Settings.Background (the interface asked the
// user for the file: the core process has no dialogs). Older copies are
// removed.
func (a *App) SetBackgroundFrom(path string) (string, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	name := fmt.Sprintf("background-%d.%s", time.Now().Unix(), ext)
	if !backgroundName.MatchString(name) {
		return "", errors.New(i18n.T("只支持 PNG、JPG、WebP、GIF、BMP 图片"))
	}
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	if fi, err := src.Stat(); err == nil && fi.Size() > maxBackground {
		return "", errors.New(i18n.T("图片太大，请选择 30 MB 以内的图片"))
	}
	dest := filepath.Join(a.dataDir(), name)
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		os.Remove(dest)
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	a.removeBackgrounds(name)
	return name, nil
}

// ClearBackground removes the background picture copies (the page has set
// Settings.Background to "").
func (a *App) ClearBackground() { a.removeBackgrounds("") }

// removeBackgrounds deletes the copies other than keep.
func (a *App) removeBackgrounds(keep string) {
	entries, _ := os.ReadDir(a.dataDir())
	for _, e := range entries {
		if n := e.Name(); n != keep && backgroundName.MatchString(n) {
			os.Remove(filepath.Join(a.dataDir(), n))
		}
	}
}
