package responses

// PublicConfigResponse describes the deployment's capabilities to the frontend.
// It is served unauthenticated, so it must never contain secrets.
type PublicConfigResponse struct {
	Edition         string           `json:"edition"`
	Version         string           `json:"version"`
	Commit          string           `json:"commit,omitempty"`
	Auth            PublicAuthConfig `json:"auth"`
	BillingEnabled  bool             `json:"billingEnabled"`
	CopilotEnabled  bool             `json:"copilotEnabled"`
	RichAPIRequired bool             `json:"richApiRequired"`
	EmailEnabled    bool             `json:"emailEnabled"`
	AllowSignup     bool             `json:"allowSignup"`
	// AgentAccessEnabled reports AGENT_ACCESS_ENABLED, so the web app can show personal access tokens.
	AgentAccessEnabled bool                     `json:"agentAccessEnabled"`
	Integrations       PublicIntegrationsConfig `json:"integrations"`
	Services           PublicServicesConfig     `json:"services"`
	Capabilities       PublicCapabilitiesConfig `json:"capabilities"`
	// AIProviders lists AI providers whose key is set in the server environment.
	AIProviders []string `json:"aiProviders"`
}

// PublicCapabilitiesConfig reports optional feature capabilities enabled on this deployment.
type PublicCapabilitiesConfig struct {
	ActionBuilderAI bool `json:"actionBuilderAI"`
}

// PublicAuthConfig tells the frontend which sign-in flow to render.
type PublicAuthConfig struct {
	Provider string `json:"provider"`
}

// PublicIntegrationsConfig reports which CRM OAuth apps are configured on this deployment.
type PublicIntegrationsConfig struct {
	HubSpot     bool `json:"hubspot"`
	Pipedrive   bool `json:"pipedrive"`
	GoHighLevel bool `json:"gohighlevel"`
}

// PublicServicesConfig reports which optional services this deployment has configured.
type PublicServicesConfig struct {
	Storage      bool `json:"storage"`
	Email        bool `json:"email"`
	Analytics    bool `json:"analytics"`
	FeatureFlags bool `json:"featureFlags"`
	Tracing      bool `json:"tracing"`
}
