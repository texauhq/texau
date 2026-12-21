package clients

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/workflow/buildinfo"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/middleware"
)

const internalSecretHeader = "X-TexAu-Internal-Secret"

type HTTPService struct {
	server         *http.Server
	config         *entities.Config
	logger         *Logger
	choicesHandler http.HandlerFunc
}

func NewHTTPService(
	config *entities.Config,
	logger *Logger,
	tracingClient tracing.Client,
	choicesHandler http.HandlerFunc,
) *HTTPService {
	hs := &HTTPService{
		config:         config,
		logger:         logger,
		choicesHandler: choicesHandler,
	}

	mux := http.NewServeMux()

	// Register health check endpoint
	mux.HandleFunc("/health", healthHandler)

	// Register choices endpoint
	mux.HandleFunc("/workflow/actions/", hs.choicesRouteHandler)

	// Wrap mux with tracing middleware
	var handler http.Handler = mux
	tracingMW := middleware.NewTracingMiddleware(tracingClient)
	handler = tracingMW.Wrap(handler)

	server := &http.Server{
		Addr:        ":" + config.ServerPort,
		Handler:     handler,
		ReadTimeout: 15 * time.Second,
		// Must stay above the 60s choices handler timeout (handlers/choices_handler.go),
		// or slow dropdowns are cut off mid-response.
		WriteTimeout: 65 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	hs.server = server
	return hs
}

func (hs *HTTPService) Start(ctx context.Context) error {
	hs.logger.WithFields(ctx, map[string]interface{}{
		"port": hs.config.ServerPort,
	}).Info("Starting HTTP server")

	go func() {
		if err := hs.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			hs.logger.WithError(ctx, err).Error("HTTP server failed")
		}
	}()

	return nil
}

func (hs *HTTPService) Stop(ctx context.Context) error {
	hs.logger.Info(ctx, "Stopping HTTP server")

	shutdownCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return hs.server.Shutdown(shutdownCtx)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":    "healthy",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"version":   buildinfo.Version,
		"commit":    buildinfo.Commit,
	})
}

// choicesRouteHandler handles requests for choices API
// Expected pattern: /workflow/actions/:actionId/input-parameters/:paramName/choices
func (hs *HTTPService) choicesRouteHandler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Check if it's the choices endpoint
	if strings.HasSuffix(path, "/choices") && r.Method == http.MethodGet {
		// Verify the path contains /input-parameters/
		if strings.Contains(path, "/input-parameters/") {
			if !hs.authorizeInternalRequest(w, r) {
				return
			}
			if hs.choicesHandler != nil {
				hs.choicesHandler(w, r)
			} else {
				http.Error(w, "Choices handler not configured", http.StatusNotImplemented)
			}
			return
		}
	}

	// Return 404 for unknown routes
	http.NotFound(w, r)
}

func (hs *HTTPService) authorizeInternalRequest(w http.ResponseWriter, r *http.Request) bool {
	var expectedSecret string
	if hs.config != nil {
		expectedSecret = hs.config.GRPCSharedSecret
	}

	// No APP_ENV bypass: the server binds all interfaces, so fail closed without a secret.
	if expectedSecret == "" {
		http.Error(w, "Internal authentication secret is not configured", http.StatusServiceUnavailable)
		return false
	}

	providedSecret := r.Header.Get(internalSecretHeader)
	if len(providedSecret) == 0 || subtle.ConstantTimeCompare([]byte(providedSecret), []byte(expectedSecret)) != 1 {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}

	return true
}
