// Package vault streams a case into an authenticated Windows user file.
// The key is unique per write. Each encrypted frame authenticates its
// position and a required final frame authenticates the end of the file.
package vault

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const magic = "TDCASE02"
const chunk = 1 << 20

var corrupt = errors.New("incomplete or damaged investigation file")
var order = binary.LittleEndian

type stream struct {
	f     *os.File
	a     cipher.AEAD
	index uint64
	buf   []byte
	end   bool
}

func openKey(f *os.File, write bool) (*stream, error) {
	var key []byte
	if write {
		key = make([]byte, 32)
		rand.Read(key)
		defer clear(key)
		wrapped, err := protect(key, false)
		if err != nil {
			return nil, err
		}
		head := order.AppendUint32([]byte(magic), uint32(len(wrapped)))
		if _, err = f.Write(append(head, wrapped...)); err != nil {
			return nil, err
		}
	} else {
		header := make([]byte, len(magic)+4)
		if _, err := io.ReadFull(f, header); err != nil || string(header[:len(magic)]) != magic {
			return nil, corrupt
		}
		n := order.Uint32(header[len(magic):])
		if n == 0 || n > 65536 {
			return nil, corrupt
		}
		wrapped := make([]byte, n)
		if _, err := io.ReadFull(f, wrapped); err != nil {
			return nil, corrupt
		}
		var err error
		key, err = protect(wrapped, true)
		if err != nil || len(key) != 32 {
			return nil, errors.New("cannot unlock investigation. Use the original Windows account and PC")
		}
		defer clear(key)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	return &stream{f: f, a: a}, err
}

func (s *stream) aad(size uint32) []byte {
	tag := order.AppendUint64([]byte(magic), s.index)
	s.index++
	return order.AppendUint32(tag, size)
}
func (s *stream) Write(p []byte) (int, error) {
	n := uint32(len(p))
	ct := s.a.Seal(nil, nil, p, s.aad(n))
	if _, err := s.f.Write(order.AppendUint32(nil, n)); err != nil {
		return 0, err
	}
	if _, err := s.f.Write(ct); err != nil {
		return 0, err
	}
	return len(p), nil
}
func (s *stream) Read(p []byte) (int, error) {
	if s.end {
		return 0, io.EOF
	}
	if len(s.buf) == 0 {
		var n uint32
		if err := binary.Read(s.f, order, &n); err != nil || n > chunk {
			return 0, corrupt
		}
		ct := make([]byte, int(n)+s.a.Overhead())
		if _, err := io.ReadFull(s.f, ct); err != nil {
			return 0, corrupt
		}
		data, err := s.a.Open(ct[:0], nil, ct, s.aad(n))
		if err != nil {
			return 0, corrupt
		}
		if n == 0 {
			var b [1]byte
			if _, err := s.f.Read(b[:]); err != io.EOF {
				return 0, corrupt
			}
			s.end = true
			return 0, io.EOF
		}
		s.buf = data
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}
func Save(ctx context.Context, path string, encode func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".case-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	s, err := openKey(f, true)
	if err != nil {
		return err
	}
	buf := bufio.NewWriterSize(s, chunk)
	z, _ := gzip.NewWriterLevel(buf, gzip.BestSpeed)
	if err = encode(z); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = buf.Flush(); err != nil {
		return err
	}
	if _, err = s.Write(nil); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func Load(path string, decode func(io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	s, err := openKey(f, false)
	if err != nil {
		return err
	}
	z, err := gzip.NewReader(s)
	if err != nil {
		return corrupt
	}
	defer z.Close()
	if err = decode(z); err != nil {
		return err
	}
	if n, err := io.Copy(io.Discard, z); n != 0 || err != nil || !s.end {
		return corrupt
	}
	return nil
}
