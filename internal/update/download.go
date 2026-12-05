package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// Download fetches u to dest. It writes dest+".part" first and renames it
// when complete, so dest is never half written; on an error or when ctx is
// cancelled the partial file is removed, leaving nothing behind. progress
// (may be nil) is told the bytes so far and the total (0 when unknown) about
// four times a second.
func Download(ctx context.Context, client *http.Client, u, dest string, progress func(done, total int64)) (err error) {
	part := dest + ".part"
	defer func() {
		if err != nil {
			os.Remove(part)
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "NextBox")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	if total < 0 {
		total = 0
	}
	var done int64
	last := time.Time{}
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total > 0 && done != total {
		return errors.New(i18n.T("下载不完整"))
	}
	if progress != nil {
		progress(done, total)
	}
	os.Remove(dest)
	return os.Rename(part, dest)
}

// VerifySHA256 checks file against a checksum file's content ("hash  name",
// as the releases publish it, or the bare hash).
func VerifySHA256(file, sums string) error {
	want := strings.ToLower(strings.TrimSpace(strings.Fields(sums + " ")[0]))
	if len(want) != 64 {
		return errors.New(i18n.T("校验文件无法识别"))
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New(i18n.T("文件校验失败，可能下载不完整或被篡改"))
	}
	return nil
}
