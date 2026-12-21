//go:build unix

package mcpbridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// swapBackSetup (from the third review's overlay G) swaps a middle folder of the path for a
// link to an outside folder right before the open, and back right after it, so resolving the
// path again finds the inside file. Only the checks on the open handle can catch it.
func swapBackSetup(t *testing.T, h *fakeHarness) (tableID, path string) {
	t.Helper()
	tableID, _ = h.newTable(t)
	dir := testImportDir(t)
	sub := filepath.Join(dir, "sub")
	require.NoError(t, os.Mkdir(sub, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "leads.csv"), []byte("Domain\na.example\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "leads.csv"), []byte("Domain\nsecret.example\n"), 0o600))
	beforeImportOpen = func() {
		require.NoError(t, os.Rename(sub, sub+"-moved"))
		require.NoError(t, os.Symlink(outside, sub))
	}
	afterImportOpen = func() {
		require.NoError(t, os.Remove(sub))
		require.NoError(t, os.Rename(sub+"-moved", sub))
	}
	t.Cleanup(func() { beforeImportOpen = func() {}; afterImportOpen = func() {} })
	return tableID, filepath.Join(sub, "leads.csv")
}

func refusesSwapBack(t *testing.T) {
	t.Helper()
	h := newBuildHarness(t)
	tableID, path := swapBackSetup(t, h)
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "invalid_arguments")
	assert.Equal(t, importPathRefused, res["message"])
	assert.Equal(t, 0, h.fake.TableRowCount(tableID), "the outside file must not be imported")
}

// m1: each handle check catches the swap on its own, so removing either one fails a test.
func TestImportHandleChecksEachCatchASwapBack(t *testing.T) {
	t.Run("both", refusesSwapBack)
	t.Run("same-file check alone", func(t *testing.T) {
		saved := openedPath
		openedPath = func(*os.File) (string, bool) { return "", false }
		t.Cleanup(func() { openedPath = saved })
		refusesSwapBack(t)
	})
	t.Run("kernel path check alone", func(t *testing.T) {
		if _, err := os.Stat("/proc/self/fd"); err != nil {
			t.Skip("no /proc/self/fd here: the kernel path check is Linux only")
		}
		saved := sameFile
		sameFile = func(os.FileInfo, os.FileInfo) bool { return true }
		t.Cleanup(func() { sameFile = saved })
		refusesSwapBack(t)
	})
}

// m10: a file with more than one hard link may be a link to a file outside the folder.
func TestImportRowsRefusesHardLinkedFiles(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	outside := filepath.Join(t.TempDir(), "secret.csv")
	require.NoError(t, os.WriteFile(outside, []byte("Domain\nsecret.example\n"), 0o600))
	inside := filepath.Join(testImportDir(t), "linked.csv")
	if err := os.Link(outside, inside); err != nil {
		t.Skipf("hard links not supported here: %v", err)
	}
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": inside}, "invalid_arguments")
	assert.Equal(t, importPathRefused, res["message"])
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))
}

// The path is resolved again after the open: a middle folder swapped for a link to an outside
// folder right after the open (and left that way) is refused even when the handle's own path
// is not available, because the path now leads outside the folder.
func TestImportRefusesAPathThatLeadsOutsideAfterTheOpen(t *testing.T) {
	saved := openedPath
	openedPath = func(*os.File) (string, bool) { return "", false }
	t.Cleanup(func() { openedPath = saved })
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	dir := testImportDir(t)
	sub := filepath.Join(dir, "after")
	require.NoError(t, os.Mkdir(sub, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "leads.csv"), []byte("Domain\na.example\n"), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "leads.csv"), []byte("Domain\nsecret.example\n"), 0o600))
	afterImportOpen = func() {
		require.NoError(t, os.Rename(sub, sub+"-moved"))
		require.NoError(t, os.Symlink(outside, sub))
	}
	t.Cleanup(func() { afterImportOpen = func() {} })
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": filepath.Join(sub, "leads.csv")}, "invalid_arguments")
	assert.Equal(t, importPathRefused, res["message"])
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))
}
