package edition

import (
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad_EmptyEditionIsOSS(t *testing.T) {
	for _, m := range []map[string]string{nil, {EnvEdition: ""}, {EnvEdition: "  "}} {
		f, err := Load(env(m))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if f != Defaults(OSS) {
			t.Fatalf("got %+v, want oss defaults", f)
		}
	}
}

func TestLoad_OSSDefaults(t *testing.T) {
	f, err := Load(env(map[string]string{EnvEdition: "OSS"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !f.IsOSS() || f.BillingEnabled || f.AuthProvider != AuthProviderLocal || f.CredentialStore != CredentialStoreDB ||
		f.CopilotEnabled || f.PlatformProvidersEnabled || f.InternalServicesEnabled || !f.ComposioManagedAuthAllowed {
		t.Fatalf("unexpected oss defaults: %+v", f)
	}
}

func TestLoad_InvalidValues(t *testing.T) {
	cases := []map[string]string{
		{EnvEdition: "enterprise"},
		{EnvBillingEnabled: "maybe"},
		{EnvAuthProvider: "okta"},
		{EnvCredentialStore: "vault"},
		{EnvCopilotEnabled: "yes please"},
		{EnvComposioManagedAuthAllowed: "not-a-bool"},
	}
	for _, c := range cases {
		if _, err := Load(env(c)); err == nil {
			t.Errorf("expected error for %v", c)
		}
	}
}
