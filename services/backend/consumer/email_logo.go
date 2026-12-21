package consumer

import (
	"context"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// hostedLogoURLs are the logo images the notification email templates link to. They live
// in a bucket that belongs to the hosted service.
var hostedLogoURLs = []string{
	"https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/texau_v3_logo.png",
	"https://texau-v3-public-assets.s3.us-east-1.amazonaws.com/master-logo_main_outlined.png",
}

// selfHostedLogoPath is where the web app serves the logo.
const selfHostedLogoPath = "/assets/brand/logo.png"

// logoRewritingProvider sends mail through another provider after pointing the hosted logo
// links at the logo the web app serves itself.
type logoRewritingProvider struct {
	next     clients.EmailProvider
	replacer *strings.Replacer
}

// withSelfHostedLogo wraps next so emails show the logo served from frontendURL. It returns
// next unchanged when frontendURL is empty, since a relative link would not load in a mail client.
func withSelfHostedLogo(next clients.EmailProvider, frontendURL string) clients.EmailProvider {
	base := strings.TrimRight(frontendURL, "/")
	if base == "" {
		return next
	}
	pairs := make([]string, 0, 2*len(hostedLogoURLs))
	for _, hosted := range hostedLogoURLs {
		pairs = append(pairs, hosted, base+selfHostedLogoPath)
	}
	return &logoRewritingProvider{next: next, replacer: strings.NewReplacer(pairs...)}
}

// withEditionLogo applies the logo rule for config's edition: installs without the hosted
// internal services get the logo served from frontendURL, the hosted service keeps next as is.
func withEditionLogo(next clients.EmailProvider, config *entities.Config, frontendURL string) clients.EmailProvider {
	if config != nil && !config.Features.InternalServicesEnabled {
		return withSelfHostedLogo(next, frontendURL)
	}
	return next
}

// SendEmail implements clients.EmailProvider.
func (p *logoRewritingProvider) SendEmail(ctx context.Context, recipients []string, subject string, body string) error {
	return p.next.SendEmail(ctx, recipients, subject, p.replacer.Replace(body))
}
