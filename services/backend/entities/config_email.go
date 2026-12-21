package entities

import "strings"

// EmailConfigured reports whether the selected email provider has credentials.
func (cfg *Config) EmailConfigured() bool {
	switch strings.ToLower(cfg.EmailProvider) {
	case "customerio":
		return cfg.CustomerIOAPIKey != ""
	case "resend":
		return cfg.ResendAPIKey != ""
	case "bird":
		return cfg.BirdAPIKey != ""
	case "smtp":
		return cfg.SMTPHost != "" && cfg.SMTPFrom != ""
	case "none":
		return false
	default:
		return false
	}
}
