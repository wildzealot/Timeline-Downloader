package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestMultipleFramesAndCanceledSave(t *testing.T) {
	b := make([]byte, 3*chunk+293)
	rand.Read(b)
	path := filepath.Join(t.TempDir(), "test.tdcase")
	encode := func(w io.Writer) error { _, err := w.Write(b); return err }
	if err := Save(t.Context(), path, encode); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Save(ctx, path, func(w io.Writer) error { return nil }); err == nil {
		t.Fatal("replaced on cancel")
	}
	var read []byte
	if err := Load(path, func(r io.Reader) error { var err error; read, err = io.ReadAll(r); return err }); err != nil || !bytes.Equal(b, read) {
		t.Fatal(err, "case data changed")
	}
	ct, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ct[len(ct)/2] ^= 0x20
	if err = os.WriteFile(path, ct, 0600); err != nil {
		t.Fatal(err)
	}
	if err = Load(path, func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err }); err == nil {
		t.Fatal("modified frame accepted")
	}
}
