package edition

import "testing"

func TestSelfHostRejectsHostedFeatures(t *testing.T) {
	for key, value := range map[string]string{EnvEdition: "hosted", EnvBillingEnabled: "true"} {
		if _, err := Load(func(k string) string {
			if k == key {
				return value
			}
			return ""
		}); err == nil {
			t.Errorf("%s=%s should fail startup", key, value)
		}
	}
}
