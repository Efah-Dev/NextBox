package sub

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"testing"
)

// A body compressed without a Content-Encoding is read as Clash clients do;
// anything else is left alone.
func TestUnpack(t *testing.T) {
	text := []byte("proxies:\n  - {name: a, type: ss, server: 1.2.3.4, port: 1, cipher: aes-128-gcm, password: x}\n")
	var gz, zl bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(text)
	w.Close()
	z := zlib.NewWriter(&zl)
	z.Write(text)
	z.Close()
	for name, in := range map[string][]byte{"gzip": gz.Bytes(), "zlib": zl.Bytes(), "plain": text} {
		if got, err := unpack(in); err != nil || !bytes.Equal(got, text) {
			t.Errorf("%s: %q", name, got)
		}
	}
	// a base64 list starting like a zlib header stays as it is
	odd := []byte{0x78, 0x9c, 'n', 'o', 't'}
	if got, err := unpack(odd); err != nil || !bytes.Equal(got, odd) {
		t.Errorf("broken zlib changed: %q", got)
	}
}
