//go:build unix

package mcpbridge

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportRowsRefusesFIFO(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	fifo := filepath.Join(testImportDir(t), "pipe.csv")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": fifo}, "invalid_arguments")
	assert.Equal(t, importPathRefused, res["message"])
}

// C2 (N7): the file read is the file checked. A folder in the middle of the path swapped for a
// link to another folder between the check and the open is caught on the open handle.
func TestImportRowsReadsTheFileItChecked(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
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
	t.Cleanup(func() { beforeImportOpen = func() {} })
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": filepath.Join(sub, "leads.csv")}, "invalid_arguments")
	assert.Equal(t, importPathRefused, res["message"])
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))
}

// m4-11: a file swapped for a link between the checks and the open is refused by the open
// itself (O_NOFOLLOW).
func TestImportOpenRefusesALinkSwappedInBeforeTheOpen(t *testing.T) {
	dir := testImportDir(t)
	target := filepath.Join(dir, "real.csv")
	require.NoError(t, os.WriteFile(target, []byte("a\n1\n"), 0o600))
	file := filepath.Join(dir, "swap.csv")
	require.NoError(t, os.WriteFile(file, []byte("a\n1\n"), 0o600))
	saved := beforeImportOpen
	beforeImportOpen = func() {
		_ = os.Remove(file)
		_ = os.Symlink(target, file)
	}
	t.Cleanup(func() { beforeImportOpen = saved })
	_, _, err := openImportFile(dir, file)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "regular .csv file")
}
