package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stage(t *testing.T, modTime time.Time) string {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "pkg")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "texau-mcp"), []byte("binary"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "mcp.md"), []byte("# doc"), 0o600))
	for _, p := range []string{dir, filepath.Join(dir, "sub"), filepath.Join(dir, "texau-mcp"), filepath.Join(dir, "sub", "mcp.md")} {
		require.NoError(t, os.Chtimes(p, modTime, modTime))
	}
	return parent
}

// Review 5, m5-11: the same files give the same bytes whatever their times, owners and modes
// on disk.
func TestArchivesAreReproducible(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	for _, name := range []string{"x.tar.gz", "x.zip"} {
		a, err := archive(stage(t, time.Now()), "pkg", name, stamp)
		require.NoError(t, err)
		b, err := archive(stage(t, time.Now().Add(-time.Hour)), "pkg", name, stamp)
		require.NoError(t, err)
		assert.Equal(t, a, b, name)
	}
}

func TestArchiveEntries(t *testing.T) {
	stamp := time.Unix(1700000000, 0).UTC()
	parent := stage(t, time.Now())

	data, err := archive(parent, "pkg", "x.tar.gz", stamp)
	require.NoError(t, err)
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Empty(t, gz.Name)
	assert.True(t, gz.ModTime.IsZero() || gz.ModTime.Unix() == 0)
	tr := tar.NewReader(gz)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		names = append(names, h.Name)
		assert.Equal(t, 0, h.Uid)
		assert.Equal(t, 0, h.Gid)
		assert.True(t, h.ModTime.Equal(stamp), h.Name)
		switch h.Name {
		case "pkg/", "pkg/sub/", "pkg/texau-mcp":
			assert.Equal(t, int64(0o755), h.Mode, h.Name)
		default:
			assert.Equal(t, int64(0o644), h.Mode, h.Name)
		}
	}
	assert.Equal(t, []string{"pkg/", "pkg/sub/", "pkg/sub/mcp.md", "pkg/texau-mcp"}, names)

	data, err = archive(parent, "pkg", "x.zip", stamp)
	require.NoError(t, err)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	for _, f := range zr.File {
		if f.Name == "pkg/texau-mcp" {
			assert.Equal(t, os.FileMode(0o755), f.Mode().Perm())
		}
		assert.True(t, f.Modified.Equal(stamp), f.Name)
	}

	_, err = archive(parent, "pkg", "x.rar", stamp)
	assert.Error(t, err)
}
