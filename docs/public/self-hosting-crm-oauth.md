# CRM OAuth (self-hosted)

OAuth apps are optional. The backend builds the redirect URI from `BACKEND_URL` and the package key:

```
${BACKEND_URL}/api/v1/integrations/callback/<packageKey>
```

With the compose default that is `http://localhost:8080/api/v1/integrations/callback/<packageKey>`. The provider redirects the user's browser to that URL. The handler reads `code` and `state`, the backend calls the token URL while handling that request, then redirects the browser to `FRONTEND_URL/oauth-status?success=<packageKey>` (or `?error=...`). The flow is bound to the browser that started it by an HttpOnly cookie set when you click Connect; a callback without `state`, or from another browser, is rejected with `?error=missing_state` or `?error=invalid_state`. Provider-initiated installs (marketplace links that skip Connect) are not supported. Requirement: the frontend and the API must share a registrable domain (for example `app.example.com` and `api.example.com`, or `localhost` on different ports), or be served through the same origin. On two unrelated sites the browser drops the cookie, because a SameSite=Lax cookie set by a cross-site fetch is blocked, and Connect then fails with `?error=invalid_state`. The cookie is set on a cross-origin request, so `CORS_ALLOWED_ORIGINS` must list `FRONTEND_URL` explicitly (the oss default does) and not `*`. A localhost callback works when that browser is on the same machine. The provider's servers do not call this URL.

The client id and secret are read from the process environment. The names below are `authConfig.client.idEnv` and `authConfig.client.secretEnv` in `db/seeds/0004_action_packages.sql`. Compose passes them through from `.env`. Empty values mean that provider is not configured.

Register the redirect URI exactly, including the package key. `GoHighLeve1Package` is spelled with a digit `1`, not the letter `l`.

| Provider | packageKey | idEnv | secretEnv |
|---|---|---|---|
| HubSpot | `HubspotPackage` | `HUBSPOT_CLIENT_ID` | `HUBSPOT_CLIENT_SECRET` |
| LeadConnector | `GoHighLeve1Package` | `GOHIGHLEVEL_CLIENT_ID` | `GOHIGHLEVEL_CLIENT_SECRET` |
| Zoho CRM | `zoho-crm-package` | `ZOHO_CRM_CLIENT_ID` | `ZOHO_CRM_CLIENT_SECRET` |
| Intercom | `IntercomPackage` | `INTERCOM_CLIENT_ID` | `INTERCOM_CLIENT_SECRET` |
| Slack | `slack-package` | `SLACK_CLIENT_ID` | `SLACK_CLIENT_SECRET` |
| Google Sheets | `google-sheets-package` | `GOOGLE_CLIENT_ID` | `GOOGLE_CLIENT_SECRET` |

The Intercom row is the package key and env names only. That connect does not work; see Intercom below.

Redirect URI examples, with `BACKEND_URL` at its default:

- `http://localhost:8080/api/v1/integrations/callback/HubspotPackage`
- `http://localhost:8080/api/v1/integrations/callback/GoHighLeve1Package`
- `http://localhost:8080/api/v1/integrations/callback/zoho-crm-package`
- `http://localhost:8080/api/v1/integrations/callback/IntercomPackage`

## What the catalog already sends

These are fixed in the seed. There is no env var to change them.

HubSpot. Authorize `https://app.hubspot.com/oauth/authorize`. Token `https://api.hubapi.com/oauth/v1/token`. Scopes: `crm.objects.contacts.read`, `crm.objects.contacts.write`, `crm.objects.companies.read`, `crm.objects.companies.write`, `crm.objects.deals.read`, `crm.objects.deals.write`, `crm.objects.owners.read`.

LeadConnector (package display name; the package key stays `GoHighLeve1Package`). Authorize `https://marketplace.gohighlevel.com/oauth/chooselocation`. Token `https://services.leadconnectorhq.com/oauth/token`. The seed stores `version_id` `69aa96c0332a0a2095b730cc` under `params.extraAuthParams`. The authorize URL builder does not copy `extraAuthParams`, so that value is not on the request. The token exchange also ignores `extraTokenParams`, including `user_type=Location`. Scopes: `contacts.readonly`, `contacts.write`, `opportunities.readonly`, `opportunities.write`, `conversations.readonly`, `conversations/message.readonly`, `conversations/message.write`, `calendars.readonly`, `calendars.write`, `calendars/events.readonly`, `calendars/events.write`, `locations.readonly`, `locations/customValues.readonly`, `locations/tasks.readonly`, `locations/tags.readonly`, `locations/customFields.readonly`, `locations/customFields.write`, `workflows.readonly`, `associations.readonly`, `associations.write`, `businesses.readonly`, `businesses.write`, `campaigns.readonly`, `companies.readonly`.

Zoho CRM. Authorize `https://accounts.zoho.com/oauth/v2/auth`, token `https://accounts.zoho.com/oauth/v2/token`. Zoho keeps each account in one data center (US, EU, India, Australia, Japan, Canada, Saudi Arabia, UK, UAE, Singapore, China). Turn on "Use the same OAuth credentials for all data centers" for your client in the Zoho API console (`api-console.zoho.com`) so Zoho sends users to their own data center. On the callback TexAu reads Zoho's `accounts-server` parameter, exchanges the code and refreshes tokens on that host, and stores it with the `api_domain` Zoho returns. Both must be real Zoho hosts or the connect is rejected. Connections made before this change keep working on India (`accounts.zoho.in`). Register the redirect URI in the console once. Scope: `ZohoCRM.modules.ALL`. Extra auth params already sent: `prompt=consent`, `access_type=offline`, `response_type=code`.

Intercom. Authorize `https://app.intercom.com/oauth`. Token `https://api.intercom.io/auth/eagle/token`. The catalog sends no scopes. The seed ships this package inactive (`isActive` false), so it is not in the Integrations list (`isActive = true`). The state-present callback treats an empty scope list as not configured. Setting `INTERCOM_CLIENT_ID` and `INTERCOM_CLIENT_SECRET` and registering the redirect URI does not complete a connect until those two change.

## Pipedrive is not this OAuth flow

`PipedrivePackage` in the same seed is an API token (`x-api-token`), not an OAuth client. It has no `idEnv`. `PIPEDRIVE_CLIENT_ID` and `PIPEDRIVE_CLIENT_SECRET` are still read into config and flip `integrations.pipedrive` on `GET /api/v1/config` when both are set. The Pipedrive package does not read those two variables.

`integrations.hubspot` and `integrations.gohighlevel` on that endpoint are true only when the matching client id and secret above are both non-empty. Intercom and Zoho are not in that flags object. Zoho's connect path still uses the env vars in the table. Intercom's does not: the seed ships it inactive and the state-present callback treats an empty scope list as not configured, so this does not work until those two change.

## Slack and Google Sheets

Slack (migration `0019_ws2_native_attio_gong_slack.sql`) connects in two ways. You can paste a Bot User OAuth Token in the app. Or you can set `SLACK_CLIENT_ID` and `SLACK_CLIENT_SECRET` and register the redirect URI `http://localhost:8080/api/v1/integrations/callback/slack-package`. The OAuth scopes are `chat:write`, `channels:read`, `groups:read`, `users:read` and `users:read.email`.

Google Sheets (migration `0020_ws2_native_intercom_and_sheets.sql`) uses OAuth. Set `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` and register the redirect URI `http://localhost:8080/api/v1/integrations/callback/google-sheets-package`. The scopes are `https://www.googleapis.com/auth/spreadsheets` and `https://www.googleapis.com/auth/drive.file`.

## Salesforce and Google Docs through Composio

Salesforce and Google Docs do not use the OAuth apps above. They connect through Composio. Set `COMPOSIO_API_KEY`, `COMPOSIO_SALESFORCE_AUTH_CONFIG_ID` and `COMPOSIO_GOOGLE_DOCS_AUTH_CONFIG_ID` in `.env`. Create the auth configs in your Composio account first. Composio sends the browser back to `${BACKEND_URL}/api/v1/integrations/composio/callback`.
