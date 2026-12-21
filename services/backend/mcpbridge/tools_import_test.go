package mcpbridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

// writeCSV writes a file into the test's import folder (testImportDir), the folder the harness
// sets as TEXAU_MCP_IMPORT_DIR.
func writeCSV(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(testImportDir(t), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// writeOutsideCSV writes a file into a folder that is not the import folder.
func writeOutsideCSV(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func csvRows(n int) string {
	var b strings.Builder
	b.WriteString("First name,Last name,Domain\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "First%d,Last%d,d%d.example\n", i, i, i)
	}
	return b.String()
}

func TestImportRowsMatchesHeadersAndSkipsBadRows(t *testing.T) {
	h := newBuildHarness(t)
	tableID, ids := h.newTable(t)
	path := writeCSV(t, "leads.csv", "\ufefffirst NAME,Last name,Domain,Extra\n"+
		"Ada,Lovelace,ada.example,x\n"+
		",,,only extra\n"+
		"Grace,Hopper,hopper.example\n"+
		"Alan,,turing.example,z\n")

	res, code, wire := h.call(t, "import_rows", map[string]any{"table_id": tableID, "path": path})
	require.Empty(t, code, wire)
	got := roundTrip(t, res)
	assert.Equal(t, float64(2), got["imported"])
	assert.Equal(t, float64(2), got["skipped"])
	skipped := got["skippedRows"].([]any)
	require.Len(t, skipped, 2)
	assert.Equal(t, float64(3), skipped[0].(map[string]any)["line"])
	assert.Contains(t, skipped[0].(map[string]any)["reason"], "empty")
	assert.Equal(t, float64(4), skipped[1].(map[string]any)["line"])
	assert.Contains(t, skipped[1].(map[string]any)["reason"], "fields")
	data := got["data"].(map[string]any)
	assert.Equal(t, []any{"Extra"}, data["unmappedHeaders"])
	assert.NotContains(t, data, "sample", "no row content is echoed")
	assert.NotContains(t, wire, "Lovelace")
	assert.Len(t, data["mapping"], 3)
	assert.Equal(t, UntrustedNotice, got["notice"])

	rows := h.fake.TableRowIDs(tableID)
	require.Len(t, rows, 2)
	assert.Equal(t, "Ada", h.fake.TableCellValue(tableID, rows[0], ids["First name"]))
	assert.Equal(t, "ada.example", h.fake.TableCellValue(tableID, rows[0], ids["Domain"]))
	assert.Nil(t, h.fake.TableCellValue(tableID, rows[1], ids["Last name"]), "empty CSV values are not written")
}

func TestImportRowsExplicitMapping(t *testing.T) {
	h := newBuildHarness(t)
	tableID, ids := h.newTable(t)
	path := writeCSV(t, "people.csv", "fname,site\nAda,ada.example\n")

	got := roundTrip(t, h.ok(t, "import_rows", map[string]any{
		"table_id": tableID, "path": path,
		"mapping": map[string]any{"fname": "First name", "site": ids["Domain"]},
	}))
	assert.Equal(t, float64(1), got["imported"])
	rows := h.fake.TableRowIDs(tableID)
	assert.Equal(t, "ada.example", h.fake.TableCellValue(tableID, rows[0], ids["Domain"]))

	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "mapping": map[string]any{"nope": "Domain"}}, "invalid_arguments")
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "mapping": map[string]any{"fname": "Domain", "site": "Domain"}}, "invalid_arguments")
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "mapping": map[string]any{"fname": "Missing"}}, "invalid_arguments")

	formula := roundTrip(t, h.ok(t, "add_column", map[string]any{"table_id": tableID, "name": "F", "kind": "formula", "formula": "UPPER({{First name}})"}))
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "mapping": map[string]any{"fname": formula["column"].(map[string]any)["id"]}}, "invalid_arguments")
	assert.Contains(t, res["message"], "plain")
	unmatched := writeCSV(t, "x.csv", "a,b\n1,2\n")
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": unmatched}, "invalid_arguments")
}

func TestImportRowsBatches(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	got := roundTrip(t, h.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "big.csv", csvRows(2500))}))
	assert.Equal(t, float64(2500), got["imported"])
	assert.Equal(t, 2500, h.fake.TableRowCount(tableID))
	// 3 mapped columns: at most 1000 rows (POST /rows) and 5000 cells (PATCH /cells/bulk) per batch.
	assert.Equal(t, []int{1000, 1000, 500}, h.fake.RowRequests())

	got = roundTrip(t, h.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "few.csv", csvRows(20)), "max_rows": 5}))
	assert.Equal(t, float64(5), got["imported"])
	assert.Equal(t, true, got["stoppedAtMaxRows"])
}

func TestImportRowsFileChecks(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	dir := testImportDir(t)
	good := writeCSV(t, "ok.csv", csvRows(1))

	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder.csv"), 0o700))
	big := filepath.Join(dir, "big.csv")
	f, err := os.Create(big)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(maxImportFileBytes+1))
	require.NoError(t, f.Close())

	cases := map[string]string{
		"not csv":      writeCSV(t, "ok.txt", csvRows(1)),
		"missing":      filepath.Join(dir, "missing.csv"),
		"directory":    filepath.Join(dir, "folder.csv"),
		"too large":    big,
		"empty":        writeCSV(t, "empty.csv", ""),
		"no data":      writeCSV(t, "header.csv", "First name\n"),
		"dup header":   writeCSV(t, "dup.csv", "Domain,domain\nx,y\n"),
		"blank header": writeCSV(t, "blank.csv", "Domain,\nx,y\n"),
		"bad quotes":   writeCSV(t, "quotes.csv", "Domain\n\"x\n"),
		"too many":     writeCSV(t, "many.csv", csvRows(maxImportRows+1)),
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "invalid_arguments")
			assert.NotContains(t, res["message"], strconv.Itoa(maxImportFileBytes+1), "no file size is reported")
		})
	}
	assert.Equal(t, 0, h.fake.TableRowCount(tableID), "a refused import writes nothing")
	h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": good, "max_rows": maxImportRows + 1}, "invalid_arguments")

	// A name relative to the import folder works; a link to another file inside it is followed.
	h.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": "ok.csv"})
	require.NoError(t, os.Symlink(good, filepath.Join(dir, "alias.csv")))
	h.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": filepath.Join(dir, "alias.csv")})
}

// C2: without TEXAU_MCP_IMPORT_DIR there is no import_rows tool at all.
func TestImportRowsNeedsImportDir(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, noImportDir)
	_, ok := h.tools["import_rows"]
	assert.False(t, ok)
	_, ok = h.tools["add_rows"]
	assert.True(t, ok)
}

// Reviewer scenario C2: a password-manager export outside the import folder. Every path the
// tool will not read gets the same message, so the agent learns nothing about the file.
func TestImportRowsRefusesFilesOutsideImportDir(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	dir := testImportDir(t)
	outside := writeOutsideCSV(t, "Chrome Passwords.csv", "name,url,username,password,note\nbank,https://bank.example,ada,hunter2,\n")
	outsideDir := filepath.Dir(outside)
	bigOutside := filepath.Join(outsideDir, "big.csv")
	f, err := os.Create(bigOutside)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(maxImportFileBytes+1))
	require.NoError(t, f.Close())
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "innocent.csv")))
	require.NoError(t, os.Symlink(outsideDir, filepath.Join(dir, "sub")))

	paths := []string{
		outside,
		filepath.Join(outsideDir, "missing.csv"),
		bigOutside,
		filepath.Join(dir, "innocent.csv"), // a link out of the folder
		filepath.Join(dir, "sub", "Chrome Passwords.csv"), // a linked parent folder
		filepath.Join(dir, "..", filepath.Base(outsideDir), "Chrome Passwords.csv"),
		"../" + filepath.Base(outsideDir) + "/Chrome Passwords.csv",
		dir + string(filepath.Separator) + ".." + string(filepath.Separator) + "x.csv",
	}
	var messages []string
	for _, p := range paths {
		res, code, wire := h.call(t, "import_rows", map[string]any{"table_id": tableID, "path": p})
		require.Equal(t, "invalid_arguments", code, "%s: %s", p, wire)
		assert.NotContains(t, wire, "hunter2")
		assert.NotContains(t, wire, "username")
		messages = append(messages, res["message"].(string))
	}
	for _, m := range messages {
		assert.Equal(t, importPathRefused, m)
	}
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))
}

// Reviewer scenario C2 (Windows): UNC and device paths are refused before any file system call,
// so Windows never connects to the host named in the path.
func TestImportRowsRefusesUNCPathsWithoutTouchingThem(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	calls := 0
	orig := evalSymlinks
	evalSymlinks = func(p string) (string, error) { calls++; return orig(p) }
	t.Cleanup(func() { evalSymlinks = orig })

	for _, p := range []string{
		`\\attacker.example\share\x.csv`,
		`//attacker.example/share/x.csv`,
		`\\?\C:\Users\ada\x.csv`,
		`\\.\pipe\x.csv`,
		`\\?\UNC\attacker.example\share\x.csv`,
	} {
		res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": p}, "invalid_arguments")
		assert.Equal(t, importPathRefused, res["message"])
	}
	assert.Zero(t, calls, "no file system call for a UNC or device path")
}

// Reviewer scenario I3 (TestReviewImportWireCap): 200 columns with 90-character headers and
// 300-character values. The result holds counts and capped header names only, never values,
// and fits the wire cap (the harness checks every result).
func TestImportRowsWideFileResultIsSmall(t *testing.T) {
	h := newBuildHarness(t)
	var header, row []string
	createCols := []any{}
	for i := 0; i < maxImportColumns; i++ {
		name := fmt.Sprintf("%03d-%s", i, strings.Repeat("h", 86))
		header = append(header, name)
		row = append(row, fmt.Sprintf("v%03d-%s", i, strings.Repeat("x", 295)))
		if i < maxCreateTableColumns {
			createCols = append(createCols, map[string]any{"name": name})
		}
	}
	tableID := roundTrip(t, h.ok(t, "create_table", map[string]any{"name": "Wide", "columns": createCols}))["tableId"].(string)
	content := strings.Join(header, ",") + "\n"
	for i := 0; i < 3; i++ {
		content += strings.Join(row, ",") + "\n"
	}
	res, code, wire := h.call(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "wide.csv", content)})
	require.Empty(t, code, wire)
	assert.Less(t, len(wire), MaxResultBytes)
	assert.NotContains(t, wire, "v000-", "no cell value is echoed")
	got := roundTrip(t, res)
	assert.Equal(t, UntrustedNotice, got["notice"])
	data := got["data"].(map[string]any)
	assert.NotContains(t, data, "sample")
	assert.EqualValues(t, maxCreateTableColumns, got["mappedColumns"])
	assert.EqualValues(t, maxImportColumns-maxCreateTableColumns, got["unmappedColumns"])
	assert.LessOrEqual(t, len(data["mapping"].([]any)), maxHeaderListed)
	assert.LessOrEqual(t, len(data["unmappedHeaders"].([]any)), maxHeaderListed)
	for _, hName := range data["unmappedHeaders"].([]any) {
		assert.LessOrEqual(t, len(hName.(string)), maxHeaderBytes)
	}
}

func TestImportRowsAutoRunGuard(t *testing.T) {
	h := newBuildHarness(t)
	h.fake.AddColumn(fakeapi.TableID, responses.ColumnResponse{
		ID: "a1000000-0000-4000-8000-0000000000e1", DisplayName: "Greeting", ColumnType: "derived", DataType: "text", ColumnOrder: 20,
		DerivedConfig: map[string]any{"formula": "x", "run_settings": map[string]any{"auto_trigger": true, "depends_on": []any{fakeapi.ColName}}},
	})
	path := writeCSV(t, "names.csv", "Name\nAda\n")
	before := h.fake.RowCount()

	// A formula auto-run spends nothing, so it needs no opt-in; the result says it started.
	got := roundTrip(t, h.ok(t, "import_rows", map[string]any{"table_id": fakeapi.TableID, "path": path}))
	assert.Equal(t, before+1, h.fake.RowCount())
	assert.NotEmpty(t, got["autoRunStarted"])

	h.fake.AddColumn(fakeapi.TableID, responses.ColumnResponse{
		ID: hookColumnID, DisplayName: "Hook", ColumnType: "processor", DataType: "json", ColumnOrder: 21,
		ProcessorConfig: map[string]any{
			"http_endpoint": map[string]any{"url": "https://hooks.example.com"},
			"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{"a1000000-0000-4000-8000-0000000000e1"}},
		},
	})
	h.fails(t, "import_rows", map[string]any{"table_id": fakeapi.TableID, "path": path, "allow_auto_run": true}, "http_column_refused")
	assert.Equal(t, before+1, h.fake.RowCount())
}

// I1 on import_rows: a paid auto-run needs the env opt-in and the argument, and the rows that
// would auto-run are held to the row cap before anything is written.
func TestImportRowsPaidAutoRun(t *testing.T) {
	h := newBuildHarness(t)
	tableID, cols := h.newTable(t)
	addPaidAutoRun(h, tableID, cols["Domain"])
	path := writeCSV(t, "domains.csv", "Domain\na.example\nb.example\nc.example\n")
	res := h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "allow_auto_run": true}, "auto_run_refused")
	assert.Contains(t, res["message"], "TEXAU_MCP_ALLOW_AUTO_RUN")
	assert.Equal(t, 0, h.fake.TableRowCount(tableID))

	open := newFakeHarness(t, fakeapi.Options{}, true, fakeapi.WorkspaceID, allowAutoRun, func(c *Config) { c.MaxRowsPerRun = 2 })
	tableID, cols = open.newTable(t)
	addPaidAutoRun(open, tableID, cols["Domain"])
	open.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path}, "auto_run_refused")
	open.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "allow_auto_run": true}, "over_row_cap")
	assert.Equal(t, 0, open.fake.TableRowCount(tableID))
	got := roundTrip(t, open.ok(t, "import_rows", map[string]any{"table_id": tableID, "path": path, "allow_auto_run": true, "max_rows": 2}))
	assert.EqualValues(t, 3, got["autoRunEstimate"].(map[string]any)["credits"])
	assert.Equal(t, 2, open.fake.TableRowCount(tableID))
}

func TestImportRowsPartialFailure(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{FailCellsBulkAfter: 1}, true, fakeapi.WorkspaceID)
	tableID, _ := h.newTable(t)
	res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "big.csv", csvRows(1500))}, "upstream_error"))
	assert.Equal(t, float64(1000), res["imported"])
	assert.Equal(t, float64(500), res["emptyRowsCreated"])
	assert.Len(t, res["emptyRowIds"], 100, "the id list is capped")
	assert.Equal(t, float64(1000), res["resumeSkipRows"])
	assert.Contains(t, res["message"], "1000")
	assert.Equal(t, []int{1000, 500}, h.fake.RowRequests(), "no POST is retried")
	assert.Equal(t, UpstreamNotice, res["notice"], "the message quotes the server's error text")

	got := roundTrip(t, h.call2(t, tableID))
	assert.Equal(t, float64(0), got["imported"])
}

// call2 resumes the failed import from resumeSkipRows; the fake still fails every PATCH, so
// nothing more lands, but the rows before resumeSkipRows are not sent again.
func (h *fakeHarness) call2(t *testing.T, tableID string) map[string]any {
	t.Helper()
	res, code, _ := h.call(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "big.csv", csvRows(1500)), "skip_rows": 1000})
	require.Equal(t, "upstream_error", code)
	assert.Equal(t, []int{1000, 500, 500}, h.fake.RowRequests())
	return res
}

// Requirement 7 / M7: a PATCH whose answer never comes back (the server applied it, then the
// connection dropped) leaves the outcome unknown. The result does not give a resume point that
// would send the batch again; it gives both possibilities and says to check with read_rows.
func TestImportRowsUnknownOutcomeDoesNotSuggestDuplicates(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{DropCellsBulkAfter: 1}, true, fakeapi.WorkspaceID)
	tableID, _ := h.newTable(t)
	res := roundTrip(t, h.fails(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "big.csv", csvRows(1500))}, "upstream_error"))
	assert.Nil(t, res["resumeSkipRows"], "no single resume point when the outcome is unknown")
	assert.Equal(t, float64(1000), res["resumeSkipRowsIfNotWritten"])
	assert.Equal(t, float64(1500), res["resumeSkipRowsIfWritten"])
	assert.Contains(t, res["message"], "unknown")
	assert.Contains(t, res["message"], "read_rows")
	assert.Equal(t, 1500, h.fake.TableRowCount(tableID))
	assert.Equal(t, []int{1000, 500}, h.fake.RowRequests(), "the PATCH is not retried")
}

func TestImportRowsCapsSample(t *testing.T) {
	h := newBuildHarness(t)
	tableID, _ := h.newTable(t)
	long := strings.Repeat("y", 30000)
	_, code, wire := h.call(t, "import_rows", map[string]any{"table_id": tableID, "path": writeCSV(t, "long.csv", "Domain\n"+long+"\n"+long+"\n")})
	require.Empty(t, code, wire)
	assert.Less(t, len(wire), 4000, "cell content is not echoed beyond a short sample")
}

// Requirement 7: add_rows whose value write gets no answer reports valuesWritten as unknown.
func TestAddRowsUnknownOutcome(t *testing.T) {
	h := newFakeHarness(t, fakeapi.Options{DropCellsBulkAfter: 1}, true, fakeapi.WorkspaceID)
	args := map[string]any{"table_id": fakeapi.TableID, "rows": []any{map[string]any{fakeapi.ColDomain: "a.example"}}}
	h.ok(t, "add_rows", args)
	res := h.fails(t, "add_rows", args, "upstream_error")
	assert.Nil(t, res["valuesWritten"])
	assert.Contains(t, res["message"], "unknown")
	assert.Contains(t, res["message"], "read_rows")
}

// m10: Windows reserved device names (CON, NUL, COM1, LPT1 ... with any extension) are refused
// from the text alone, before any file system call, on every platform.
func TestImportRowsRefusesWindowsDeviceNames(t *testing.T) {
	calls := 0
	saved := evalSymlinks
	evalSymlinks = func(p string) (string, error) { calls++; return saved(p) }
	t.Cleanup(func() { evalSymlinks = saved })
	dir := testImportDir(t)
	for _, name := range []string{"COM1.csv", "con.csv", "NUL.csv", "lpt9.csv", "Aux.CSV", "com¹.csv", "sub/PRN.csv", "CON .csv", "COM1.tar.csv"} {
		_, _, err := resolveImportPathRoot(dir, name)
		assert.Error(t, err, name)
	}
	assert.Equal(t, 0, calls, "refused before any file system call")
	assert.False(t, windowsDeviceName("console.csv"))
	assert.False(t, windowsDeviceName("com10.csv"))
	assert.False(t, windowsDeviceName("leads.csv"))
}

// m4-10: device names are checked only in the part of the path inside the import folder, so a
// folder under one named aux or com1 still works with absolute paths.
func TestImportFolderUnderADeviceNamedFolderWorks(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "aux", "com1")
	require.NoError(t, os.MkdirAll(parent, 0o700))
	file := filepath.Join(parent, "leads.csv")
	require.NoError(t, os.WriteFile(file, []byte("a\n1\n"), 0o600))
	_, _, err := resolveImportPathRoot(parent, file)
	require.NoError(t, err, "absolute path")
	_, _, err = resolveImportPathRoot(parent, "leads.csv")
	require.NoError(t, err, "relative path")
	for _, p := range []string{filepath.Join(parent, "nul.csv"), filepath.Join(parent, "sub", "CON.csv"), "Aux.csv"} {
		_, _, err = resolveImportPathRoot(parent, p)
		assert.Error(t, err, p)
	}
}

// m4-11: an empty path and an unreadable import folder are refused.
func TestImportPathEdgeCases(t *testing.T) {
	_, _, err := resolveImportPathRoot(testImportDir(t), "   ")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "path is required")
	assert.True(t, tooBroadImportDir(filepath.Join(t.TempDir(), "missing")), "a folder that cannot be resolved is refused")
}
