package mcpbridge

import (
	"os"
	"path/filepath"
	"strings"
)

// importPathRefused is the one message for every path import_rows will not read, whatever the
// reason (outside the import folder, missing, a link out, not a regular file, a UNC or device
// path), so a refusal says nothing about what exists on the computer or how big it is.
const importPathRefused = "path must name a regular .csv file inside the import folder (TEXAU_MCP_IMPORT_DIR); " +
	"ask the person to copy the file there"

// evalSymlinks is filepath.EvalSymlinks; tests replace it to count file system calls.
var evalSymlinks = filepath.EvalSymlinks

// beforeImportOpen runs between resolving the path and opening it, and afterImportOpen right
// after the open; tests use them to change the folder in those windows.
var (
	beforeImportOpen = func() {}
	afterImportOpen  = func() {}
)

// sameFile is os.SameFile; tests replace it to check that each handle check works alone.
var sameFile = os.SameFile

// windowsDeviceName reports whether any part of p (the path inside the import folder) is a
// Windows reserved device name (CON, PRN, AUX, NUL, COM0-9, LPT0-9, and the superscript-digit
// forms), with or without an extension and trailing spaces or dots. Windows opens the device, not a file, for such a name in any folder.
// It is checked from the text alone, before any file system call, on every platform.
func windowsDeviceName(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		base := part
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		base = strings.ToUpper(strings.TrimRight(base, " ."))
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return true
		}
		if len(base) >= 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
			switch base[3:] {
			case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "\u00b9", "\u00b2", "\u00b3":
				return true
			}
		}
	}
	return false
}

// isWindowsSpecialPath reports, from the text alone, whether p is a UNC path (\\host\share,
// //host/share) or a Windows device path (\\?\..., \\.\...). Opening a UNC path makes Windows
// connect to that host and send the user's NTLM hash, so these are refused before any file
// system call. Both separators are checked on every platform.
func isWindowsSpecialPath(p string) bool {
	if len(p) < 2 {
		return false
	}
	sep := func(b byte) bool { return b == '\\' || b == '/' }
	return sep(p[0]) && sep(p[1])
}

// within reports whether p is strictly inside root (both cleaned, same form).
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveImportPathRoot returns the real path of the CSV file import_rows may read, and the
// resolved import folder: p (absolute, or relative to importDir) must, after resolving every
// link, be a regular .csv file strictly inside the resolved importDir. UNC and device paths,
// Windows reserved device names, and paths outside importDir as written, are refused before
// any file system call on them. Every refusal has the same message.
func resolveImportPathRoot(importDir, p string) (string, string, error) {
	refused := invalidArgs(importPathRefused)
	p = strings.TrimSpace(p)
	if p == "" {
		return "", "", invalidArgs("path is required")
	}
	if importDir == "" || strings.ContainsRune(p, 0) || isWindowsSpecialPath(p) {
		return "", "", refused
	}
	if !filepath.IsAbs(p) {
		if filepath.VolumeName(p) != "" {
			return "", "", refused
		}
		p = filepath.Join(importDir, p)
	}
	p = filepath.Clean(p)
	// Device names are checked in the part inside the import folder only: the folder itself
	// may sit under a folder named aux or com1. A path outside it is refused below anyway.
	if rel, err := filepath.Rel(filepath.Clean(importDir), p); err != nil || windowsDeviceName(rel) {
		return "", "", refused
	}
	if isWindowsSpecialPath(p) || !strings.EqualFold(filepath.Ext(p), ".csv") {
		return "", "", refused
	}
	root, err := evalSymlinks(importDir)
	if err != nil {
		return "", "", invalidArgs("the import folder (TEXAU_MCP_IMPORT_DIR) cannot be read")
	}
	if !within(filepath.Clean(importDir), p) && !within(root, p) {
		return "", "", refused
	}
	real, err := evalSymlinks(p)
	if err != nil || !within(root, real) || !strings.EqualFold(filepath.Ext(real), ".csv") {
		return "", "", refused
	}
	info, err := os.Lstat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", "", refused
	}
	return real, root, nil
}

// openImportFile opens the CSV file import_rows may read and checks the open handle, so the
// file checked is the file read: path resolution and containment as resolveImportPathRoot, then
// an open that does not follow a link in the last part (O_NOFOLLOW, and O_NONBLOCK so a pipe
// cannot hang the open, where the platform has them), then on the handle: a regular file, and
// still the file inside the import folder (the handle's own path on Linux, /proc/self/fd; on
// every platform the path resolved again and compared with os.SameFile). It returns the file,
// open, with its FileInfo; every failure is the one importPathRefused message. A file with more
// than one hard link is refused where the platform reports links (unix).
func openImportFile(importDir, p string) (*os.File, os.FileInfo, error) {
	real, root, err := resolveImportPathRoot(importDir, p)
	if err != nil {
		return nil, nil, err
	}
	refused := invalidArgs(importPathRefused)
	beforeImportOpen()
	f, err := openNoFollow(real)
	afterImportOpen()
	if err != nil {
		return nil, nil, refused
	}
	fail := func() (*os.File, os.FileInfo, error) {
		_ = f.Close()
		return nil, nil, refused
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || multiplyLinked(info) {
		return fail()
	}
	if opened, ok := openedPath(f); ok && (!within(root, opened) || !strings.EqualFold(filepath.Ext(opened), ".csv")) {
		return fail()
	}
	again, err := evalSymlinks(real)
	if err != nil || !within(root, again) {
		return fail()
	}
	st, err := os.Stat(again)
	if err != nil || !sameFile(info, st) {
		return fail()
	}
	return f, info, nil
}
