// Command fakeapi serves the in-memory TexAu API from package fakeapi on a local port, for manual
// and agent smoke tests of texau-mcp. It logs the listen address and the seeded login to stderr.
package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/texauhq/texau-v3-workflows/services/backend/mcpbridge/fakeapi"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "listen address (port 0 picks a free port)")
	credits := flag.Float64("estimate-credits", 0, "credits every run estimate returns (0 means 3)")
	flag.Parse()

	logger := logrus.New()
	logger.SetOutput(os.Stderr)
	logger.SetFormatter(&logrus.JSONFormatter{})

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.WithFields(logrus.Fields{"addr": *addr, "error": err.Error()}).Error("listen failed")
		os.Exit(1)
	}
	fake := fakeapi.New(fakeapi.Options{EstimateCredits: *credits})
	srv := &http.Server{Handler: fake.Handler(), ReadHeaderTimeout: 10 * time.Second}

	logger.WithFields(logrus.Fields{
		"addr":           ln.Addr().String(),
		"apiUrl":         "http://" + ln.Addr().String() + "/api/v1",
		"email":          fakeapi.Email,
		"password":       fakeapi.Password,
		"workspaceId":    fakeapi.WorkspaceID,
		"tableId":        fakeapi.TableID,
		"firstRowDomain": fakeapi.FirstRowDomain,
	}).Info("fake TexAu API listening")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.WithFields(logrus.Fields{"error": err.Error()}).Error("serve failed")
		os.Exit(1)
	}
}
