package router

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
)

// applyTrustedProxies limits whose X-Forwarded-For header c.ClientIP() believes.
// Empty list, hosted: trust only private and loopback senders (the VPC load
// balancer), never the open internet, so a spoofed XFF cannot pick the client IP.
// Empty list, local auth: trust no proxies. Compose publishes the backend on all
// interfaces and does not sit behind a load balancer, so a spoofed XFF must not
// open a fresh rate-limit bucket.
// A bad value stops startup, because Gin then trusts nobody and every user would
// share one rate-limit bucket.
// privateProxyRanges is the hosted default: loopback and RFC 1918 / ULA ranges.
var privateProxyRanges = []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}

func applyTrustedProxies(r *gin.Engine, proxies []string, authProvider string) {
	if len(proxies) == 0 {
		if authProvider == edition.AuthProviderLocal {
			if err := r.SetTrustedProxies(nil); err != nil {
				log.Fatalf("local mode: trust no proxies: %v", err)
			}
			log.Printf("WARNING: TRUSTED_PROXIES is not set; local mode ignores X-Forwarded-For")
			return
		}
		if err := r.SetTrustedProxies(privateProxyRanges); err != nil {
			log.Fatalf("hosted mode: default trusted proxies: %v", err)
		}
		log.Printf("WARNING: TRUSTED_PROXIES is not set; trusting X-Forwarded-For only from private and loopback addresses")
		return
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		log.Fatalf("invalid TRUSTED_PROXIES %q: %v", proxies, err)
	}
}
