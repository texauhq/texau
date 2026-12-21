package handlers

// SuggestionItem is a copilot prompt suggestion shown on the empty state.
type SuggestionItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

var suggestionPool = []SuggestionItem{
	{Title: "LinkedIn → Waterfall Email → HubSpot", Description: "Take LinkedIn profile URLs, find work emails using a waterfall of providers, and push the enriched contacts to HubSpot."},
	{Title: "LinkedIn → Waterfall Email → Lemlist", Description: "Take LinkedIn profile URLs, find work emails via waterfall enrichment, and enroll each contact into a Lemlist campaign."},
	{Title: "LinkedIn → Waterfall Email + Phone → Reply.io", Description: "Take LinkedIn profile URLs, find work emails and phone numbers via waterfall enrichment, and add contacts to a Reply.io sequence."},
	{Title: "LinkedIn → Waterfall Email → HubSpot", Description: "Take LinkedIn profile URLs, find verified work emails via waterfall enrichment, and sync contacts to HubSpot."},
	{Title: "Names + Domains → Waterfall Email → Pipedrive", Description: "Take contact first names, last names, and company domains, find their work emails via waterfall enrichment, and create deals in Pipedrive."},
	{Title: "LinkedIn → Waterfall Email + Phone → Instantly Campaign", Description: "Take LinkedIn profile URLs, find emails and phone numbers via waterfall enrichment, and enroll contacts into an Instantly campaign."},
	{Title: "LinkedIn → Waterfall Enrich → Zoho CRM", Description: "Take LinkedIn profile URLs, enrich each profile with full person and company data via waterfall, and push to Zoho CRM."},
	{Title: "LinkedIn → Waterfall Email → Smartlead Sequence", Description: "Take LinkedIn profile URLs, find verified work emails via waterfall enrichment, and add each contact to a Smartlead email sequence."},
	{Title: "Emails → Verify → Remove Bounces → Instantly", Description: "Take a list of email addresses, verify all of them, remove hard bounces, and upload the clean list to an Instantly campaign."},
	{Title: "LinkedIn → Waterfall Email → HeyReach Outreach", Description: "Take LinkedIn profile URLs, find work emails via waterfall enrichment, and enroll contacts in a HeyReach LinkedIn outreach campaign."},
	{Title: "Names + Domains → Waterfall Email → Lemlist", Description: "Take contact names and company domains, find work emails via waterfall enrichment, verify them, and enroll in a Lemlist sequence."},
	{Title: "LinkedIn → Waterfall Email → LeadConnector", Description: "Take LinkedIn profile URLs, find work emails via waterfall enrichment, and create or update contacts in LeadConnector."},
	{Title: "LinkedIn → Waterfall Email → Pipedrive", Description: "Take LinkedIn profile URLs, find verified work emails via waterfall enrichment, and create contact records in Pipedrive."},
	{Title: "LinkedIn → Waterfall Email → Instantly Campaign", Description: "Take LinkedIn profile URLs, find work emails via waterfall, and push verified contacts into an Instantly campaign."},
	{Title: "LinkedIn → Waterfall Enrich → Reply.io", Description: "Take LinkedIn profile URLs, enrich each contact with email and company data via waterfall, and add to a Reply.io sequence."},
	{Title: "LinkedIn → Waterfall Enrich → HubSpot Deals", Description: "Take LinkedIn profile URLs, enrich each contact with work email and company data via waterfall, and create associated deals in HubSpot."},
	{Title: "LinkedIn → Waterfall Phone → Lemlist Call Sequence", Description: "Take LinkedIn profile URLs, find phone numbers using a waterfall of providers, and enroll contacts in a Lemlist call sequence."},
	{Title: "LinkedIn → Waterfall Email + Phone → HubSpot", Description: "Take LinkedIn profile URLs, enrich with work emails and phone numbers via waterfall, and push contacts to HubSpot."},
	{Title: "LinkedIn → AI Personalization → Smartlead Campaign", Description: "Take LinkedIn profile URLs, enrich each contact, add an AI-generated personalized opening line, and push to a Smartlead campaign."},
	{Title: "HubSpot Contacts → Fill Missing Emails → Sync Back", Description: "Pull contacts from HubSpot that have missing emails, find emails via waterfall enrichment, and sync the updated records back to HubSpot."},
	{Title: "LinkedIn → Waterfall Enrich → Zoho CRM Leads", Description: "Take LinkedIn profile URLs, enrich each contact with email, phone, and company data via waterfall, and create leads in Zoho CRM."},
	{Title: "LinkedIn → Waterfall Email → Reply.io Sequence", Description: "Take LinkedIn profile URLs, find verified work emails via waterfall, and add each contact to a Reply.io outreach sequence."},
	{Title: "Names + Domains → Waterfall Email → Instantly Campaign", Description: "Take contact names and company domains, find verified work emails via waterfall enrichment, and push to an Instantly email campaign."},
	{Title: "LinkedIn → Waterfall Email + Phone → HubSpot", Description: "Take LinkedIn profile URLs, find work emails and phone numbers via waterfall enrichment, and push all data to HubSpot."},
	{Title: "Names + Domains → Waterfall Email → Zoho CRM", Description: "Take contact first names, last names, and company domains, find their work emails via waterfall enrichment, and create leads in Zoho CRM."},
}
