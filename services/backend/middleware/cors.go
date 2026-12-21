package middleware

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// CORS middleware (config-driven)
type CORS struct {
	cfg *entities.Config
}

func NewCORS(cfg *entities.Config) *CORS {
	return &CORS{cfg: cfg}
}

func (c *CORS) Handler() gin.HandlerFunc {
	// If no config or disabled, return no-op middleware
	if c == nil || c.cfg == nil || !c.cfg.CORSEnabled {
		return func(ctx *gin.Context) { ctx.Next() }
	}

	corsConfig := cors.Config{
		AllowCredentials: c.cfg.CORSAllowCredentials,
		MaxAge:           time.Duration(c.cfg.CORSMaxAgeSeconds) * time.Second,
		AllowMethods:     c.cfg.CORSAllowedMethods,
		AllowHeaders:     c.cfg.CORSAllowedHeaders,
		ExposeHeaders:    c.cfg.CORSExposeHeaders,
	}

	// If env has the cors config , we shoudl make sure to set the allowed origin to true as it defualts to false
	if len(c.cfg.CORSAllowedOrigins) == 0 {
		// Fail closed: fall back to the frontend origin instead of allowing every origin.
		corsConfig.AllowOrigins = []string{c.cfg.FrontendURL}
	} else if len(c.cfg.CORSAllowedOrigins) == 1 && c.cfg.CORSAllowedOrigins[0] == "*" {
		corsConfig.AllowAllOrigins = true
	} else {
		corsConfig.AllowOrigins = append([]string(nil), c.cfg.CORSAllowedOrigins...)
	}

	// Opt-in TOOLS_ALLOWED_ORIGINS (e.g. https://tools.texau.com) for browser-direct integration push.
	// Wildcards are ignored here so TOOLS_ALLOWED_ORIGINS stays explicit and fail-closed.
	if !corsConfig.AllowAllOrigins && len(c.cfg.ToolsAllowedOrigins) > 0 {
		seen := make(map[string]bool, len(corsConfig.AllowOrigins))
		for _, o := range corsConfig.AllowOrigins {
			seen[o] = true
		}
		for _, raw := range c.cfg.ToolsAllowedOrigins {
			origin := strings.TrimSpace(raw)
			if origin == "" || origin == "*" || seen[origin] {
				continue
			}
			corsConfig.AllowOrigins = append(corsConfig.AllowOrigins, origin)
			seen[origin] = true
		}
	}

	// Safety for deployment incase we forget to modify env variables
	if corsConfig.AllowCredentials && corsConfig.AllowAllOrigins {
		log.Println("CORS: disabling AllowCredentials because AllowAllOrigins is set; use explicit origins when credentials are required")
		corsConfig.AllowCredentials = false
	}

	corsHandler := cors.New(corsConfig)
	return func(ctx *gin.Context) {
		// A form post that opens a new tab is a navigation, not a CORS request, and the browser
		// sends its Origin anyway. The handler checks that origin itself, so skip the 403 here.
		if ctx.Request.Method == http.MethodPost &&
			ctx.Request.Header.Get("Sec-Fetch-Mode") == "navigate" &&
			ctx.Request.URL.Path == oauthStartPath {
			ctx.Next()
			return
		}
		corsHandler(ctx)
	}
}

const oauthStartPath = "/api/v1/integrations/oauth/start"
