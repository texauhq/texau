// Command distarchive writes the texau-mcp release archives byte for byte the same on every
// machine that uses the same Go toolchain: scripts/dist-mcp.sh runs it with go run, so the
// only compressor is the pinned toolchain's (no Python or system zlib).
//
//	go run ./cmd/texau-mcp/internal/distarchive <parent folder> <folder name> <archive.tar.gz|archive.zip>
//
// Entries are sorted, owned by 0:0, dated SOURCE_DATE_EPOCH, with mode 0755 for folders and
// executables and 0644 otherwise; the gzip header holds no name or time.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		fail(errors.New("usage: distarchive <parent folder> <folder name> <archive.tar.gz|archive.zip>"))
	}
	epoch, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64)
	if err != nil || epoch < 315532800 {
		fail(errors.New("SOURCE_DATE_EPOCH must be a time from 1980 on"))
	}
	data, err := archive(os.Args[1], os.Args[2], os.Args[3], time.Unix(epoch, 0).UTC())
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(os.Args[3], data, 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	_, _ = fmt.Fprintln(os.Stderr, "distarchive:", err)
	os.Exit(1)
}

type entry struct {
	rel  string
	full string
	dir  bool
	mode int64
}

// entries lists name and everything under it, sorted by slash path.
func entries(parent, name string) ([]entry, error) {
	var out []entry
	err := filepath.WalkDir(filepath.Join(parent, name), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", rel)
		}
		mode := int64(0o644)
		if d.IsDir() || info.Mode().Perm()&0o111 != 0 {
			mode = 0o755
		}
		out = append(out, entry{rel: filepath.ToSlash(rel), full: path, dir: d.IsDir(), mode: mode})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, err
}

// archive returns the archive of parent/name, a .tar.gz or a .zip as dest's name says.
func archive(parent, name, dest string, stamp time.Time) ([]byte, error) {
	list, err := entries(parent, name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if strings.HasSuffix(dest, ".zip") {
		zw := zip.NewWriter(&buf)
		zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
			return flate.NewWriter(w, flate.BestCompression)
		})
		for _, e := range list {
			h := &zip.FileHeader{Name: e.rel, Method: zip.Deflate, Modified: stamp}
			if e.dir {
				h.Name += "/"
				h.Method = zip.Store
				h.SetMode(fs.ModeDir | fs.FileMode(e.mode))
			} else {
				h.SetMode(fs.FileMode(e.mode))
			}
			w, err := zw.CreateHeader(h)
			if err != nil {
				return nil, err
			}
			if !e.dir {
				if err := copyFile(w, e.full); err != nil {
					return nil, err
				}
			}
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	if !strings.HasSuffix(dest, ".tar.gz") {
		return nil, errors.New("the archive name must end in .tar.gz or .zip")
	}
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(gz)
	for _, e := range list {
		h := &tar.Header{Name: e.rel, Mode: e.mode, ModTime: stamp, Format: tar.FormatPAX, Typeflag: tar.TypeReg}
		if e.dir {
			h.Name += "/"
			h.Typeflag = tar.TypeDir
		} else {
			info, err := os.Stat(e.full)
			if err != nil {
				return nil, err
			}
			h.Size = info.Size()
		}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if !e.dir {
			if err := copyFile(tw, e.full); err != nil {
				return nil, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func copyFile(w io.Writer, path string) error {
	f, err := os.Open(path) // #nosec G304 -- a file of the staged release folder
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = io.Copy(w, f)
	return err
}
