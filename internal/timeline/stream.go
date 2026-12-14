package timeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

var streamCategory = regexp.MustCompile(`^AdvancedHunting-[a-zA-Z][a-zA-Z0-9_]{0,127}$`)
var streamDirectory = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func validateStream(raw []byte, tenant *string) error {
	var v struct {
		Category, TenantID string
		Properties         map[string]json.RawMessage
	}
	if json.Unmarshal(raw, &v) != nil || !streamCategory.MatchString(v.Category) || !streamDirectory.MatchString(v.TenantID) || len(v.Properties) == 0 {
		return errors.New("choose a dedicated folder of Defender stream messages with category, tenantId and properties")
	}
	if tenant != nil {
		if *tenant != "" && !strings.EqualFold(*tenant, v.TenantID) {
			return errors.New("mixed Microsoft directories detected. Choose a folder for just one organization")
		}
		*tenant = v.TenantID
	}
	return nil
}

type StreamFile struct {
	Name           string
	Size, Modified int64
}

func StreamFiles(ctx context.Context, root *os.Root) ([]StreamFile, error) {
	var files []StreamFile
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		ext := path.Ext(strings.TrimSuffix(strings.ToLower(name), ".gz"))
		if ext != ".json" && ext != ".jsonl" && ext != ".ndjson" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			files = append(files, StreamFile{name, info.Size(), info.ModTime().UnixNano()})
		}
		return nil
	})
	slices.SortFunc(files, func(a, b StreamFile) int { return strings.Compare(a.Name, b.Name) })
	return files, err
}

// Rebuild from the complete folder when it changes. A growing hourly blob
// must never append its already-seen prefix. Reject a scan that races a write.
func (s *Store) ReadStreams(ctx context.Context, root *os.Root, files []StreamFile, tenant string) error {
	for _, file := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f, err := root.FS().Open(file.Name)
		if err != nil {
			return err
		}
		hash := sha256.New()
		src := Source{Name: file.Name, Provider: "Defender stream"}
		err = s.readInput(ctx, io.TeeReader(f, hash), &src, func() {}, &tenant)
		f.Close()
		if err != nil {
			return err
		}
		if src.Skipped > 0 || src.Rows == 0 {
			return errors.New("a stream file contains missing or unreadable events")
		}
		src.SHA256 = hex.EncodeToString(hash.Sum(nil))
		s.AddSource(src)
	}
	if s.Info.Rows == 0 {
		return errors.New("waiting for Defender stream files")
	}
	after, err := StreamFiles(ctx, root)
	if err != nil {
		return err
	}
	if !slices.Equal(files, after) {
		return errors.New("stream files changed during the read. The next scan will try again")
	}
	s.Info.Tenant = tenant
	s.Info.Scope = "Defender stream folder"
	s.Info.Warnings = []string{"This snapshot contains the messages present in the selected folder. Stream delivery and retention have not been verified against Microsoft."}
	return s.SetBounds()
}
