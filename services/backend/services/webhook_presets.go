package services

// WebhookPresetColumn defines a default table column mapped from an incoming vendor webhook payload.
type WebhookPresetColumn struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	PayloadPath string `json:"payload_path"`
}

// WebhookPreset describes a pre-configured GTM vendor inbound webhook template.
type WebhookPreset struct {
	Key               string                 `json:"key"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	AuthType          string                 `json:"auth_type"`
	SignatureHeader   string                 `json:"signature_header"`
	DefaultColumns    []WebhookPresetColumn  `json:"default_columns"`
	SamplePayload     map[string]interface{} `json:"sample_payload"`
	SetupInstructions []string               `json:"setup_instructions"`
}

// GetWebhookPresets returns the built-in catalog of 6 GTM vendor inbound webhook presets.
// A fresh copy is built on each call so callers cannot mutate shared state.
func GetWebhookPresets() []WebhookPreset {
	return []WebhookPreset{
		{
			Key:             "rb2b",
			Name:            "RB2B",
			Description:     "Capture person-level US website visitor identifications from RB2B into your table in real time.",
			AuthType:        webhookAuthTypeBearer,
			SignatureHeader: "Authorization",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "LinkedIn URL", Type: "url", PayloadPath: "LinkedIn URL"},
				{Name: "First Name", Type: "text", PayloadPath: "First Name"},
				{Name: "Last Name", Type: "text", PayloadPath: "Last Name"},
				{Name: "Title", Type: "text", PayloadPath: "Title"},
				{Name: "Company Name", Type: "text", PayloadPath: "Company Name"},
				{Name: "Business Email", Type: "email", PayloadPath: "Business Email"},
				{Name: "Website", Type: "url", PayloadPath: "Website"},
				{Name: "Captured URL", Type: "url", PayloadPath: "Captured URL"},
				{Name: "Seen At", Type: "date", PayloadPath: "Seen At"},
			},
			SamplePayload: map[string]interface{}{
				"LinkedIn URL":   "https://example.com/in/jane-doe",
				"First Name":     "Jane",
				"Last Name":      "Doe",
				"Title":          "VP of Sales",
				"Company Name":   "Acme Corp",
				"Business Email": "jane.doe@acme.com",
				"Website":        "https://acme.com",
				"Industry":       "Software Development",
				"Employee Count": "51-200",
				"Captured URL":   "https://yourcompany.com/pricing",
				"Seen At":        "2026-04-01T14:22:00Z",
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"In RB2B, open Integrations -> Webhook and click Add Webhook.",
				"Paste the TexAu webhook URL as the destination endpoint.",
				"Set the Authorization header to Bearer <your-secret> (at least 16 characters) and save.",
				"Send a test visitor event from RB2B to verify rows populate in your table.",
			},
		},
		{
			Key:             "typeform",
			Name:            "Typeform",
			Description:     "Ingest Typeform form submissions with verified Typeform-Signature HMAC-SHA256 base64 signatures.",
			AuthType:        webhookAuthTypeHMACSHA256Base64,
			SignatureHeader: "Typeform-Signature",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "Event ID", Type: "text", PayloadPath: "event_id"},
				{Name: "Form ID", Type: "text", PayloadPath: "form_response.form_id"},
				{Name: "Submitted At", Type: "date", PayloadPath: "form_response.submitted_at"},
				{Name: "Email", Type: "email", PayloadPath: "form_response.answers[0].email"},
				{Name: "Name", Type: "text", PayloadPath: "form_response.answers[1].text"},
			},
			SamplePayload: map[string]interface{}{
				"event_id":   "01J1TYPEFORMEVENT00001",
				"event_type": "form_response",
				"form_response": map[string]interface{}{
					"form_id":      "lT4Z3j",
					"token":        "a3a12ec67a1365927098a606107fac15",
					"submitted_at": "2026-04-01T15:30:00Z",
					"answers": []interface{}{
						map[string]interface{}{
							"type":  "email",
							"email": "alex@acme.com",
							"field": map[string]interface{}{"id": "email_field", "type": "email"},
						},
						map[string]interface{}{
							"type":  "text",
							"text":  "Alex Rivera",
							"field": map[string]interface{}{"id": "name_field", "type": "short_text"},
						},
					},
				},
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"In Typeform, open your form -> Connect -> Webhooks -> Add a webhook.",
				"Paste the TexAu webhook URL and enable the webhook.",
				"Open Edit -> Secret, enter a shared secret (at least 16 characters), and enter the same secret in TexAu.",
				"Click View deliveries -> Send test request in Typeform to confirm signature verification succeeds.",
			},
		},
		{
			Key:             "intercom",
			Name:            "Intercom",
			Description:     "Receive Intercom contact and conversation webhook events verified with X-Hub-Signature HMAC-SHA1.",
			AuthType:        webhookAuthTypeHMACSHA1,
			SignatureHeader: "X-Hub-Signature",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "Topic", Type: "text", PayloadPath: "topic"},
				{Name: "Contact ID", Type: "text", PayloadPath: "data.item.id"},
				{Name: "Email", Type: "email", PayloadPath: "data.item.email"},
				{Name: "Name", Type: "text", PayloadPath: "data.item.name"},
				{Name: "Role", Type: "text", PayloadPath: "data.item.role"},
				{Name: "Created At", Type: "number", PayloadPath: "created_at"},
			},
			SamplePayload: map[string]interface{}{
				"type":       "notification_event",
				"topic":      "contact.user.created",
				"created_at": 1775058000,
				"data": map[string]interface{}{
					"type": "notification_event_data",
					"item": map[string]interface{}{
						"type":  "contact",
						"id":    "660c1a2b3c4d5e6f7a8b9c0d",
						"role":  "user",
						"email": "sam.chen@globex.io",
						"name":  "Sam Chen",
					},
				},
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"In the Intercom Developer Hub, select your app and open Configure -> Webhooks.",
				"Paste the TexAu webhook URL as the Endpoint URL and subscribe to topics such as contact.user.created or conversation.user.created.",
				"Copy your Intercom app Client Secret (at least 16 characters) into TexAu's webhook secret field.",
				"Use Intercom's Ping test button to verify X-Hub-Signature HMAC-SHA1 authentication.",
			},
		},
		{
			Key:             "beehiiv",
			Name:            "beehiiv",
			Description:     "Stream new and updated beehiiv newsletter subscribers directly into your enrichment table.",
			AuthType:        webhookAuthTypeBearer,
			SignatureHeader: "Authorization",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "Event Type", Type: "text", PayloadPath: "event_type"},
				{Name: "Subscriber ID", Type: "text", PayloadPath: "data.id"},
				{Name: "Email", Type: "email", PayloadPath: "data.email"},
				{Name: "Status", Type: "text", PayloadPath: "data.status"},
				{Name: "UTM Source", Type: "text", PayloadPath: "data.utm_source"},
				{Name: "Created At", Type: "number", PayloadPath: "data.created"},
			},
			SamplePayload: map[string]interface{}{
				"event_type": "subscription.confirmed",
				"data": map[string]interface{}{
					"id":                "bhv_01j1beehiiv00001",
					"email":             "taylor@startup.dev",
					"status":            "active",
					"utm_source":        "linkedin",
					"utm_medium":        "organic",
					"subscription_tier": "free",
					"created":           1775058600,
				},
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"In beehiiv, go to Settings -> Integrations -> Webhooks and click New Webhook.",
				"Paste the TexAu webhook URL and select subscriber events (e.g., subscription.confirmed).",
				"Add a custom Authorization header set to Bearer <your-secret> (at least 16 characters) matching your TexAu webhook secret.",
				"Trigger a test webhook delivery to verify rows appear in your table.",
			},
		},
		{
			Key:             "calendly",
			Name:            "Calendly",
			Description:     "Capture booked and canceled Calendly meetings verified with Calendly-Webhook-Signature timestamped HMAC-SHA256.",
			AuthType:        webhookAuthTypeHMACCalendly,
			SignatureHeader: "Calendly-Webhook-Signature",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "Event", Type: "text", PayloadPath: "event"},
				{Name: "Invitee Name", Type: "text", PayloadPath: "payload.name"},
				{Name: "Invitee Email", Type: "email", PayloadPath: "payload.email"},
				{Name: "Event Name", Type: "text", PayloadPath: "payload.scheduled_event.name"},
				{Name: "Start Time", Type: "date", PayloadPath: "payload.scheduled_event.start_time"},
				{Name: "Timezone", Type: "text", PayloadPath: "payload.timezone"},
			},
			SamplePayload: map[string]interface{}{
				"event": "invitee.created",
				"payload": map[string]interface{}{
					"name":     "Jordan Lee",
					"email":    "jordan@northstar.co",
					"timezone": "America/New_York",
					"scheduled_event": map[string]interface{}{
						"name":       "30 Minute Product Demo",
						"start_time": "2026-04-03T16:00:00Z",
						"end_time":   "2026-04-03T16:30:00Z",
					},
				},
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"Create a Calendly webhook subscription via the Calendly API for events invitee.created and invitee.canceled.",
				"Provide a signing_key (at least 16 characters) when creating the subscription and store the same secret in TexAu.",
				"Book a test meeting to confirm invitee rows populate in your table.",
			},
		},
		{
			Key:             "browse_ai",
			Name:            "Browse AI",
			Description:     "Ingest completed Browse AI robot scraping and monitoring task results automatically.",
			AuthType:        webhookAuthTypeBearer,
			SignatureHeader: "Authorization",
			DefaultColumns: []WebhookPresetColumn{
				{Name: "Event", Type: "text", PayloadPath: "event"},
				{Name: "Task ID", Type: "text", PayloadPath: "task.id"},
				{Name: "Robot ID", Type: "text", PayloadPath: "task.robotId"},
				{Name: "Status", Type: "text", PayloadPath: "task.status"},
				{Name: "Origin URL", Type: "url", PayloadPath: "task.inputParameters.originUrl"},
				{Name: "Finished At", Type: "number", PayloadPath: "task.finishedAt"},
			},
			SamplePayload: map[string]interface{}{
				"event": "task.finishedSuccessfully",
				"task": map[string]interface{}{
					"id":         "task_01j1browseai0001",
					"robotId":    "robot_01j1browseai0001",
					"status":     "successful",
					"finishedAt": 1775059200000,
					"inputParameters": map[string]interface{}{
						"originUrl": "https://example.com/directory",
					},
					"capturedTexts": map[string]interface{}{
						"title": "Example Company Directory",
					},
				},
			},
			SetupInstructions: []string{
				"Copy your TexAu incoming webhook URL.",
				"In Browse AI, open your robot -> Integrate -> Webhooks and click Add Webhook.",
				"Paste the TexAu webhook URL and subscribe to task.finishedSuccessfully.",
				"Add an Authorization header with Bearer <your-secret> (at least 16 characters) matching your TexAu webhook secret.",
				"Run the robot once to confirm captured items stream into your table.",
			},
		},
	}
}

// GetWebhookPresets exposes the built-in vendor preset catalog on the service interface.
func (s *service) GetWebhookPresets() []WebhookPreset {
	return GetWebhookPresets()
}
