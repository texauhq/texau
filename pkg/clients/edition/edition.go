// Package edition resolves the deployment edition (hosted cloud vs. self-hosted OSS)
// and the feature switches derived from it.
//
// EDITION only sets defaults. Every switch can be overridden with its own env var, so
// business logic should depend on the individual switches, never on the edition itself.
package edition

import (
	"fmt"
	"strconv"
	"strings"
)

// Edition identifies a deployment flavour.
type Edition string

const (
	// Hosted is the TexAu cloud deployment. It must be set explicitly with EDITION=hosted.
	Hosted Edition = "hosted"
	// OSS is the self-hosted open-source deployment (default when EDITION is empty).
	OSS Edition = "oss"
)

// Auth providers.
const (
	AuthProviderClerk = "clerk"
	AuthProviderLocal = "local"
)

// Credential stores.
const (
	CredentialStoreSecretsManager = "secretsmanager"
	CredentialStoreDB             = "db"
)

// Env var names.
const (
	EnvEdition                    = "EDITION"
	EnvBillingEnabled             = "BILLING_ENABLED"
	EnvAuthProvider               = "AUTH_PROVIDER"
	EnvCredentialStore            = "CREDENTIAL_STORE"
	EnvCopilotEnabled             = "COPILOT_ENABLED"
	EnvPlatformProvidersEnabled   = "PLATFORM_PROVIDERS_ENABLED"
	EnvInternalServicesEnabled    = "INTERNAL_SERVICES_ENABLED"
	EnvComposioManagedAuthAllowed = "COMPOSIO_MANAGED_AUTH_ALLOWED"
)

// Features is the resolved set of edition-dependent switches.
type Features struct {
	Edition Edition

	// BillingEnabled turns on Stripe, plans/trials, credit reservation and entitlement limits.
	BillingEnabled bool
	// AuthProvider is "clerk" or "local" (backend-issued JWT).
	AuthProvider string
	// CredentialStore is where integration credentials live: "secretsmanager" or "db".
	CredentialStore string
	// CopilotEnabled wires the Copilot routes and the external agent service.
	CopilotEnabled bool
	// PlatformProvidersEnabled allows TexAu-provided (platform) API keys for enrichment.
	// When false, enrichment requires the workspace's own RichAPI key.
	PlatformProvidersEnabled bool
	// InternalServicesEnabled allows TexAu-internal services: Emailable sign-up checks,
	// Supabase provider sync and the API gateway shared key.
	InternalServicesEnabled bool
	// ComposioManagedAuthAllowed allows falling back to Composio's managed OAuth apps
	// when a package's custom authConfigIdEnv is unset. Defaults to true on OSS and
	// false on hosted cloud (fail closed).
	ComposioManagedAuthAllowed bool
}

// IsOSS reports whether the edition is the self-hosted OSS edition.
func (f Features) IsOSS() bool { return f.Edition == OSS }

// Defaults returns the switch defaults for an edition.
func Defaults(e Edition) Features {
	if e == OSS {
		return Features{
			Edition:                    OSS,
			BillingEnabled:             false,
			AuthProvider:               AuthProviderLocal,
			CredentialStore:            CredentialStoreDB,
			CopilotEnabled:             false,
			PlatformProvidersEnabled:   false,
			InternalServicesEnabled:    false,
			ComposioManagedAuthAllowed: true,
		}
	}
	return Features{
		Edition:                    Hosted,
		BillingEnabled:             true,
		AuthProvider:               AuthProviderClerk,
		CredentialStore:            CredentialStoreSecretsManager,
		CopilotEnabled:             true,
		PlatformProvidersEnabled:   true,
		InternalServicesEnabled:    true,
		ComposioManagedAuthAllowed: false,
	}
}

// Load resolves Features from env vars via getenv (typically os.Getenv).
// An empty EDITION means oss; hosted must say EDITION=hosted. For the other switches an empty
// value means "not set" and falls back to the edition default.
func Load(getenv func(string) string) (Features, error) {
	rawEdition := strings.ToLower(strings.TrimSpace(getenv(EnvEdition)))
	var e Edition
	switch rawEdition {
	case string(Hosted):
		e = Hosted
	case "", string(OSS):
		// Empty falls back to oss so a forgotten EDITION never turns on hosted billing and Clerk.
		e = OSS
	default:
		return Features{}, fmt.Errorf("invalid %s %q: must be %q or %q", EnvEdition, rawEdition, Hosted, OSS)
	}

	f := Defaults(e)
	var err error

	if f.BillingEnabled, err = boolOverride(getenv, EnvBillingEnabled, f.BillingEnabled); err != nil {
		return Features{}, err
	}
	if f.CopilotEnabled, err = boolOverride(getenv, EnvCopilotEnabled, f.CopilotEnabled); err != nil {
		return Features{}, err
	}
	if f.PlatformProvidersEnabled, err = boolOverride(getenv, EnvPlatformProvidersEnabled, f.PlatformProvidersEnabled); err != nil {
		return Features{}, err
	}
	if f.InternalServicesEnabled, err = boolOverride(getenv, EnvInternalServicesEnabled, f.InternalServicesEnabled); err != nil {
		return Features{}, err
	}
	if f.ComposioManagedAuthAllowed, err = boolOverride(getenv, EnvComposioManagedAuthAllowed, f.ComposioManagedAuthAllowed); err != nil {
		return Features{}, err
	}
	if f.AuthProvider, err = enumOverride(getenv, EnvAuthProvider, f.AuthProvider, AuthProviderClerk, AuthProviderLocal); err != nil {
		return Features{}, err
	}
	if f.CredentialStore, err = enumOverride(getenv, EnvCredentialStore, f.CredentialStore, CredentialStoreSecretsManager, CredentialStoreDB); err != nil {
		return Features{}, err
	}

	if !hostedBuild && (f.Edition == Hosted || f.BillingEnabled) {
		return Features{}, fmt.Errorf("self-host builds require EDITION=oss and BILLING_ENABLED=false")
	}
	return f, nil
}

func boolOverride(getenv func(string) string, key string, def bool) (bool, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s %q: must be a boolean", key, raw)
	}
	return v, nil
}

func enumOverride(getenv func(string) string, key, def string, allowed ...string) (string, error) {
	raw := strings.ToLower(strings.TrimSpace(getenv(key)))
	if raw == "" {
		return def, nil
	}
	for _, a := range allowed {
		if raw == a {
			return raw, nil
		}
	}
	return "", fmt.Errorf("invalid %s %q: must be one of %s", key, raw, strings.Join(allowed, ", "))
}
