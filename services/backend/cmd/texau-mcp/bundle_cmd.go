package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

const bundleUsageText = "Usage:\n" +
	"  texau-mcp bundle validate <file>\n" +
	"  texau-mcp bundle export [--package <key>] [--action <key>] [--waterfall <key>] [--out <file>]\n" +
	"  texau-mcp bundle import <file> [--apply] [--overwrite] [--allow-system-overwrite]\n"

func runBundle(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, bundleUsageText)
		return 2
	}
	switch args[0] {
	case "validate":
		return runBundleValidate(args[1:], stdout, stderr)
	case "export":
		return runBundleExport(args[1:], getenv, stdout, stderr)
	case "import":
		return runBundleImport(args[1:], getenv, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown bundle subcommand %q\n%s", args[0], bundleUsageText)
		return 2
	}
}

func runBundleValidate(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		_, _ = io.WriteString(stderr, "Usage: texau-mcp bundle validate <file>\n")
		return 2
	}
	raw, err := readBundleFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to read bundle: %v\n", err)
		return 1
	}
	var bundle bundlevalidator.IntegrationBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		res := bundlevalidator.Result{
			Valid: false,
			Errors: []bundlevalidator.Diagnostic{
				{
					Path:     "",
					Code:     "invalid_json",
					Message:  fmt.Sprintf("invalid bundle JSON: %v", err),
					Severity: bundlevalidator.SeverityError,
				},
			},
		}
		_ = writeJSONIndent(stdout, res)
		return 1
	}
	res := bundlevalidator.ValidateBundle(&bundle, len(raw), bundlevalidator.Options{})
	if err := writeJSONIndent(stdout, res); err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to write diagnostics: %v\n", err)
		return 1
	}
	if !res.Valid {
		return 1
	}
	return 0
}

func runBundleExport(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	var pkgKey, actKey, wfKey, outFile string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--package":
			if i+1 >= len(args) {
				_, _ = io.WriteString(stderr, "--package requires a value\n")
				return 2
			}
			i++
			pkgKey = args[i]
		case strings.HasPrefix(arg, "--package="):
			pkgKey = strings.TrimPrefix(arg, "--package=")
		case arg == "--action":
			if i+1 >= len(args) {
				_, _ = io.WriteString(stderr, "--action requires a value\n")
				return 2
			}
			i++
			actKey = args[i]
		case strings.HasPrefix(arg, "--action="):
			actKey = strings.TrimPrefix(arg, "--action=")
		case arg == "--waterfall":
			if i+1 >= len(args) {
				_, _ = io.WriteString(stderr, "--waterfall requires a value\n")
				return 2
			}
			i++
			wfKey = args[i]
		case strings.HasPrefix(arg, "--waterfall="):
			wfKey = strings.TrimPrefix(arg, "--waterfall=")
		case arg == "--out":
			if i+1 >= len(args) {
				_, _ = io.WriteString(stderr, "--out requires a path\n")
				return 2
			}
			i++
			outFile = args[i]
		case strings.HasPrefix(arg, "--out="):
			outFile = strings.TrimPrefix(arg, "--out=")
		default:
			_, _ = fmt.Fprintf(stderr, "unknown argument %q\n%s", arg, bundleUsageText)
			return 2
		}
	}

	pkgKey = strings.TrimSpace(pkgKey)
	actKey = strings.TrimSpace(actKey)
	wfKey = strings.TrimSpace(wfKey)
	if pkgKey == "" && actKey == "" && wfKey == "" {
		_, _ = io.WriteString(stderr, "at least one of --package, --action, or --waterfall is required\n")
		return 2
	}

	client, err := newBundleClient(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}

	q := url.Values{}
	if pkgKey != "" {
		q.Set("packageKey", pkgKey)
	}
	if actKey != "" {
		q.Set("actionKey", actKey)
	}
	if wfKey != "" {
		q.Set("waterfallKey", wfKey)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var bundle map[string]any
	if err := client.DoRaw(ctx, http.MethodGet, "/admin/bundles/export", q, "", nil, &bundle); err != nil {
		_, _ = fmt.Fprintf(stderr, "export failed: %v\n", err)
		return 1
	}

	encoded, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to encode bundle: %v\n", err)
		return 1
	}
	encoded = append(encoded, '\n')

	if outFile != "" {
		if err := os.WriteFile(outFile, encoded, 0o600); err != nil {
			_, _ = fmt.Fprintf(stderr, "failed to write %s: %v\n", outFile, err)
			return 1
		}
		return 0
	}
	if _, err := stdout.Write(encoded); err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to write bundle: %v\n", err)
		return 1
	}
	return 0
}

func runBundleImport(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	var filePath string
	var apply, overwrite, allowSystemOverwrite bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--apply":
			apply = true
		case "--overwrite":
			overwrite = true
		case "--allow-system-overwrite":
			allowSystemOverwrite = true
		default:
			if strings.HasPrefix(arg, "-") {
				_, _ = fmt.Fprintf(stderr, "unknown flag %q\n%s", arg, bundleUsageText)
				return 2
			}
			if filePath != "" {
				_, _ = io.WriteString(stderr, "only one bundle file may be specified\n")
				return 2
			}
			filePath = arg
		}
	}
	if filePath == "" {
		_, _ = io.WriteString(stderr, "Usage: texau-mcp bundle import <file> [--apply] [--overwrite] [--allow-system-overwrite]\n")
		return 2
	}

	raw, err := readBundleFile(filePath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to read bundle: %v\n", err)
		return 1
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		_, _ = io.WriteString(stderr, "bundle file must contain a valid JSON object\n")
		return 1
	}

	client, err := newBundleClient(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}

	q := url.Values{}
	q.Set("dryRun", strconv.FormatBool(!apply))
	q.Set("overwrite", strconv.FormatBool(overwrite))
	q.Set("allowSystemOverwrite", strconv.FormatBool(allowSystemOverwrite))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var resp map[string]any
	if err := client.DoRaw(ctx, http.MethodPost, "/admin/bundles/import", q, "", json.RawMessage(trimmed), &resp); err != nil {
		_, _ = fmt.Fprintf(stderr, "import failed: %v\n", err)
		return 1
	}
	if err := writeJSONIndent(stdout, resp); err != nil {
		_, _ = fmt.Fprintf(stderr, "failed to write import result: %v\n", err)
		return 1
	}
	if valid, ok := resp["valid"].(bool); ok && !valid {
		return 1
	}
	return 0
}

func newBundleClient(getenv func(string) string) (*mcpbridge.Client, error) {
	cfg, err := mcpbridge.LoadConfig(getenv)
	if err != nil {
		return nil, err
	}
	if err := cfg.TransportError(); err != nil {
		return nil, err
	}
	warnInsecureOptIn(cfg)
	return mcpbridge.NewClient(cfg, mcpbridge.TokenStore{Path: cfg.TokenFile}, newLogger()), nil
}

func readBundleFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("bundle path must be a regular file")
	}
	if info.Size() > bundlevalidator.MaxBundleSizeBytes {
		return nil, fmt.Errorf("bundle file size %d exceeds maximum of %d bytes (5 MB)", info.Size(), bundlevalidator.MaxBundleSizeBytes)
	}
	return os.ReadFile(path) // #nosec G304 -- user-specified CLI path
}

func writeJSONIndent(w io.Writer, v any) error {
	encoded, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	_, err = w.Write(encoded)
	return err
}
