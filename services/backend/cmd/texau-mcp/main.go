package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge"
)

const usageText = "Usage: texau-mcp [serve|version|login [--email <email>] [--token | --token-file-in <path>]|logout|bundle <validate|export|import> ...]\n"

// tokenPipeHelp says how to give login --token the token without putting it on a command line.
const tokenPipeHelp = "The API token is read from standard input or a file, never from an argument or an " +
	"environment variable (both end up in shell history and process lists). For example:\n" +
	"  texau-mcp login --token < token.txt\n" +
	"  pbpaste | texau-mcp login --token          (macOS)\n" +
	"  texau-mcp login --token-file-in token.txt\n" +
	"or run texau-mcp login --token and paste it at the prompt"

// warnInsecureOptIn warns on stderr when TEXAU_MCP_ALLOW_INSECURE_HTTP lets texau-mcp send the
// password or token in clear text.
func warnInsecureOptIn(cfg mcpbridge.Config) {
	if host, insecure := cfg.InsecureRemote(); insecure && cfg.AllowInsecureHTTP {
		_, _ = os.Stderr.WriteString("Warning: TEXAU_MCP_ALLOW_INSECURE_HTTP=true: your password or token is sent in " +
			"clear text to " + host + ", which is not this machine. Anyone on the network can copy it. Use https:// " +
			"unless the network is trusted.\n")
	}
}

func versionLine() string {
	return mcpbridge.ServerName + " " + mcpbridge.ServerVersion + "\n"
}

func newLogger() *logrus.Logger {
	logger := logrus.New()
	logger.SetOutput(os.Stderr)
	logger.SetFormatter(&logrus.JSONFormatter{})

	level := logrus.WarnLevel
	if raw := strings.TrimSpace(os.Getenv("TEXAU_MCP_LOG_LEVEL")); raw != "" {
		if parsed, err := logrus.ParseLevel(raw); err == nil {
			level = parsed
		}
	}
	logger.SetLevel(level)
	return logger
}

func main() {
	subcmd := "serve"
	if len(os.Args) > 1 {
		subcmd = os.Args[1]
	}

	switch subcmd {
	case "serve":
		if len(os.Args) > 2 {
			_, _ = os.Stderr.WriteString(usageText)
			os.Exit(2)
		}
		cfg, err := mcpbridge.LoadConfig(os.Getenv)
		if err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(2)
		}
		logger := newLogger()
		if err := cfg.TransportError(); err != nil {
			// The server still starts, so the AI app can show why: every call that would send the
			// token is refused with insecure_transport.
			logger.WithFields(logrus.Fields{
				"code": "insecure_transport",
			}).Error(err.Error())
		}
		warnInsecureOptIn(cfg)
		// A missing or insecure token file does not stop the server: each tool call returns not_logged_in.
		client := mcpbridge.NewClient(cfg, mcpbridge.TokenStore{Path: cfg.TokenFile}, logger)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		// With an API token, only the tools its scopes allow are offered.
		startCtx, cancelStart := context.WithTimeout(ctx, 30*time.Second)
		tools, err := mcpbridge.ToolsForSession(startCtx, cfg, client)
		cancelStart()
		srv := mcpbridge.NewServer(logger, tools)
		if err != nil {
			logger.WithFields(logrus.Fields{
				"error": err.Error(),
			}).Warn("could not read the API token's scopes; only whoami is offered until a later read succeeds")
			srv.RetryToolsWith(func(ctx context.Context) ([]mcpbridge.Tool, error) {
				return mcpbridge.ToolsForSession(ctx, cfg, client)
			})
		}
		if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
			logger.WithFields(logrus.Fields{
				"error": err.Error(),
			}).Error("mcp server exited with error")
			os.Exit(1)
		}
	case "version":
		if len(os.Args) > 2 {
			_, _ = os.Stderr.WriteString(usageText)
			os.Exit(2)
		}
		_, _ = os.Stdout.WriteString(versionLine())
	case "login":
		runLogin(os.Args[2:])
	case "logout":
		if len(os.Args) > 2 {
			_, _ = os.Stderr.WriteString(usageText)
			os.Exit(2)
		}
		runLogout()
	case "bundle":
		os.Exit(runBundle(os.Args[2:], os.Getenv, os.Stdout, os.Stderr))
	default:
		_, _ = os.Stderr.WriteString(usageText)
		os.Exit(2)
	}
}

func runLogin(args []string) {
	opts, err := parseLoginArgs(args)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		_, _ = os.Stderr.WriteString(usageText)
		os.Exit(2)
	}
	cfg, err := mcpbridge.LoadConfig(os.Getenv)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	// Refuse before reading a password or token that could not be sent safely.
	if err := cfg.TransportError(); err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	warnInsecureOptIn(cfg)
	logger := newLogger()
	client := mcpbridge.NewClient(cfg, mcpbridge.TokenStore{Path: cfg.TokenFile}, logger)
	in := bufio.NewReader(os.Stdin)
	if opts.token {
		runTokenLogin(cfg, client, in, opts.tokenFile)
		return
	}
	email := opts.email
	if strings.TrimSpace(email) == "" {
		promptOnTerminal(os.Stderr, "Email: ")
		line, readErr := readLine(in)
		if readErr != nil || strings.TrimSpace(line) == "" {
			_, _ = os.Stderr.WriteString("email is required\n")
			os.Exit(1)
		}
		email = strings.TrimSpace(line)
	}
	promptOnTerminal(os.Stderr, "Password: ")
	password, err := readPassword(in, int(os.Stdin.Fd()), os.Stderr)
	if err != nil || password == "" {
		_, _ = os.Stderr.WriteString("password is required\n")
		os.Exit(1)
	}
	expires, err := client.Login(context.Background(), email, password)
	if err != nil {
		logger.WithFields(logrus.Fields{
			"error": err.Error(),
		}).Debug("login failed")
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	_, _ = os.Stderr.WriteString("Logged in. Token expires " + expires + ".\n")
}

func runLogout() {
	cfg, err := mcpbridge.LoadConfig(os.Getenv)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	logger := newLogger()
	client := mcpbridge.NewClient(cfg, mcpbridge.TokenStore{Path: cfg.TokenFile}, logger)
	if err := client.Logout(context.Background()); err != nil {
		logger.WithFields(logrus.Fields{
			"error": err.Error(),
		}).Debug("logout failed")
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	_, _ = os.Stderr.WriteString("Logged out. An API token stays valid until it expires or is revoked in Settings → API tokens.\n")
}

// loginOptions are the parsed login arguments.
type loginOptions struct {
	email string
	// token: sign in with a personal access token, read from tokenFile or else standard input.
	token     bool
	tokenFile string
}

func parseLoginArgs(args []string) (loginOptions, error) {
	var opts loginOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--password" || arg == "-password" || strings.HasPrefix(arg, "--password="):
			return loginOptions{}, errors.New("password cannot be passed as a flag")
		case arg == "--email":
			if i+1 >= len(args) {
				return loginOptions{}, errors.New("--email requires a value")
			}
			i++
			opts.email = args[i]
		case strings.HasPrefix(arg, "--email="):
			opts.email = strings.TrimPrefix(arg, "--email=")
		case arg == "--token":
			opts.token = true
		case arg == "--token-file-in":
			if i+1 >= len(args) {
				return loginOptions{}, errors.New("--token-file-in requires a path")
			}
			i++
			opts.token, opts.tokenFile = true, args[i]
		case strings.HasPrefix(arg, "--token-file-in="):
			opts.token, opts.tokenFile = true, strings.TrimPrefix(arg, "--token-file-in=")
		case strings.HasPrefix(arg, "--token="), strings.HasPrefix(arg, "txp_"):
			// Never echo the value: it may be the token.
			return loginOptions{}, errors.New("the API token cannot be passed as an argument. " + tokenPipeHelp +
				"  (texau-mcp login --token <file also works)")
		default:
			if opts.token {
				return loginOptions{}, errors.New("unexpected argument after --token. " + tokenPipeHelp +
					"  (texau-mcp login --token <file also works)")
			}
			return loginOptions{}, errors.New("unknown argument (see usage)")
		}
	}
	if opts.token && opts.email != "" {
		return loginOptions{}, errors.New("--email and --token cannot be used together")
	}
	if opts.token && opts.tokenFile == "" && len(args) > 1 {
		return loginOptions{}, errors.New("--token takes no value. " + tokenPipeHelp)
	}
	return opts, nil
}

// maxTokenInput is the most bytes read as a token: a token is 47 characters.
const maxTokenInput = 4096

// readTokenFrom reads the first line of r as the token. It reads at most maxTokenInput+1
// bytes, so a stream without a line break cannot fill memory.
func readTokenFrom(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, maxTokenInput+1)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("could not read the API token")
	}
	if len(line) > maxTokenInput {
		return "", errors.New("the input is too long to be an API token")
	}
	token := strings.TrimSpace(line)
	if token == "" {
		return "", errors.New("no API token was given. " + tokenPipeHelp)
	}
	return token, nil
}

// readTokenFile reads the token from a regular file of at most maxTokenInput bytes. It warns
// on warn when other users can read the file.
func readTokenFile(path string, warn io.Writer) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", errors.New("cannot read the token file: " + err.Error())
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("the token file is not a regular file")
	}
	if info.Size() > maxTokenInput {
		return "", errors.New("the token file is too large to hold an API token")
	}
	f, err := os.Open(path) // #nosec G304 -- the person names the file
	if err != nil {
		return "", errors.New("cannot read the token file: " + err.Error())
	}
	defer func() { _ = f.Close() }()
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		_, _ = io.WriteString(warn, "Warning: other users on this computer can read "+path+". Delete it once you are "+
			"signed in, and if others may have read it, revoke the token in Settings → API tokens and create a new one.\n")
	}
	return readTokenFrom(f)
}

// runTokenLogin signs in with a personal access token.
func runTokenLogin(cfg mcpbridge.Config, client *mcpbridge.Client, in *bufio.Reader, tokenFile string) {
	var token string
	var err error
	if tokenFile != "" {
		token, err = readTokenFile(tokenFile, os.Stderr)
	} else {
		if stdinIsTerminal() {
			promptOnTerminal(os.Stderr, "API token: ")
			token, err = readPassword(in, int(os.Stdin.Fd()), os.Stderr)
			if err == nil && strings.TrimSpace(token) == "" {
				err = errors.New("no API token was given. " + tokenPipeHelp)
			}
			token = strings.TrimSpace(token)
		} else {
			token, err = readTokenFrom(in)
		}
	}
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	info, err := client.LoginWithAPIToken(ctx, token)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
	_, _ = fmt.Fprintf(os.Stderr, "Signed in with the API token %q for workspace %s.\nScopes: %s\nExpires: %s\n"+
		"texau-mcp works only in this workspace. Revoke the token in Settings → API tokens when you no longer need it.\n",
		info.Name, info.WorkspaceID, strings.Join(info.Scopes, ", "), info.ExpiresAt)
}

// promptOnTerminal writes text only when standard input is a terminal.
func promptOnTerminal(w io.Writer, text string) {
	if !stdinIsTerminal() {
		return
	}
	_, _ = io.WriteString(w, text)
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	line = strings.TrimRight(line, "\r\n")
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if line == "" && errors.Is(err, io.EOF) {
		return "", io.EOF
	}
	return line, nil
}
