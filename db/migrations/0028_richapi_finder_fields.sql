-- RichAPI rejects unknown body fields with 400 "Unknown input field(s)".
-- Email Finder accepts company_name, not company. Phone Finder accepts domain, first_name,
-- last_name and linkedin_url: it takes no email, and its "company" input is the company domain.
-- The seed rows carry the same fix for fresh installs; this updates databases seeded before it.
UPDATE public."ActionRegistry"
SET "actionConfig" = replace("actionConfig"::text, '"company": "{{company}}"', '"company_name": "{{company}}"')::jsonb,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id IN ('019dde20-d7b3-70f5-b9d0-67e9d065a885', '019dde1c-c8b0-7683-840d-f80c5ad6d6db')
  AND "actionConfig"::text LIKE '%"company": "{{company}}"%';

UPDATE public."ActionRegistry"
SET "actionConfig" = replace("actionConfig"::text, '"email": "{{email}}", "company": "{{company}}"', '"domain": "{{company}}"')::jsonb,
    "inputParameterSchema" = replace("inputParameterSchema"::text,
      '{"name": "company", "type": "string", "optional": true, "displayName": "Company", "dataSemanticType": "text"}, {"name": "email", "type": "string", "optional": true, "displayName": "Email", "dataSemanticType": "email"}, ',
      '{"name": "company", "type": "string", "optional": true, "displayName": "Company Domain", "dataSemanticType": "companyDomain"}, ')::jsonb,
    "updatedAt" = CURRENT_TIMESTAMP
WHERE id = '019dde5b-eb03-7a2f-bd08-b33164935f74'
  AND "actionConfig"::text LIKE '%"email": "{{email}}", "company": "{{company}}"%';
