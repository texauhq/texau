# Templates

TexAu ships with 53 active templates. This page lists each one with the keys it needs and the input columns you fill in.

## How to read this page

- RichAPI means a RichAPI key connected in your workspace. See [Self-hosting](self-hosting.md#richapi).
- OpenRouter means `OPENROUTER_API_KEY` in `.env`. You can also add your own key in the app.
- AI-Ark means an AI-Ark key connected in your workspace.
- Other names, such as Slack or HubSpot, mean a vendor account connected under Integrations.
- 22 templates need only RichAPI, or RichAPI and OpenRouter. Their two tables come first. Start there.
- The 21 templates that call a vendor integration were tested against mock vendors only. Test them with your own account before you rely on them.

Counts: 49 templates use RichAPI, 46 use OpenRouter, 11 use AI-Ark, and 6 use Composio (Salesforce or Google Docs).

## Templates that need only RichAPI and OpenRouter

| Template | Key | Keys needed | Inputs |
|---|---|---|---|
| Enrich Inbound Leads & Write Personalized Emails | `enrich-inbound-leads-personalized-emails` | RichAPI, OpenRouter | Work Email, Full Name, Company LinkedIn URL |
| Automated Pre-Call Research for AEs | `automated-pre-call-research-for-aes` | RichAPI, OpenRouter | Prospect Email, Company Domain, Company LinkedIn URL |
| Write Personalized Emails Based on Website Data | `write-personalized-emails-from-website-data` | RichAPI, OpenRouter | First Name, Company Name, Website URL |
| Personalize Emails Using Press Clips, Customers & Jobs | `personalize-emails-press-customers-jobs` | RichAPI, OpenRouter | First Name, Company Name, Website URL, Target Job Title, Job Search Limit |
| Draft Outbound Email with 5 Unique Personas | `draft-outbound-email-5-unique-personas` | RichAPI, OpenRouter | Company Name, Company Domain, Your Product Pitch, Company LinkedIn URL |
| Outbound Competitor Displacement with Tech Stack Data | `outbound-competitor-displacement-tech-stack` | RichAPI, OpenRouter | Company Name, Website URL, Target Competitor, Company LinkedIn URL |
| Enrich Account List with Fundraising & Investors | `enrich-account-list-fundraising-investors` | RichAPI, OpenRouter | Company Name, Company LinkedIn URL |
| ICP & Competitive Intelligence Briefs for Any Company | `icp-competitive-intelligence-briefs` | RichAPI, OpenRouter | Company Name, Website URL, Company LinkedIn URL |
| Find Local Businesses via Google Maps & Enrich | `find-local-businesses-google-maps-enrich` | RichAPI, OpenRouter | Business Category Query, City or Region |
| Web Traffic & SEO Intelligence Enrichment Table | `web-traffic-seo-intelligence-enrichment` | RichAPI, OpenRouter | Website URL |
| Find SMB Contacts & Write Personalized Compliment | `find-smb-contacts-and-write-compliment` | RichAPI, OpenRouter | Business Name, Business Website URL |
| Company Names to Clean Verified Domains | `company-names-to-clean-domains` | RichAPI, OpenRouter | Raw Company Name |
| Open Roles & Employee Headcount from Company URL | `open-roles-and-headcount-from-company-url` | RichAPI, OpenRouter | Company Website URL, Role / Department Keyword, Job Search Limit |
| Personalize Emails to Companies Based on Their ICP | `personalize-emails-by-company-icp` | RichAPI, OpenRouter | Prospect First Name, Company Name, Company Website URL, Your Core Offer |
| Personalize Outbound by Prospect Main Challenges | `personalize-outbound-by-prospect-challenges` | RichAPI, OpenRouter | Prospect LinkedIn URL, Company Website URL, Your Solution Focus |
| Personalize B2B Outreach by Tech Stack & AI Sentiment | `personalize-b2b-outreach-by-tech-stack-sentiment` | RichAPI, OpenRouter | Prospect LinkedIn URL, Company Website URL, Target Tech Keyword, LinkedIn Posts Limit |
| Extract Competitor Top Customers from URL | `extract-competitor-top-customers-from-url` | RichAPI, OpenRouter | Competitor Website URL, Sitemap Filter Keyword |
| Find Company Funding Stage, Amount & Lead Investors | `find-company-funding-stage-and-investors` | RichAPI, OpenRouter | Company Name |
| Find Retail Companies with Active Promotions | `find-retail-companies-active-promotions` | RichAPI, OpenRouter | Retail Brand Name, Storefront URL, Target Tech or Competitor |
| E-Commerce Product Pricing & ICP ROI Qualifier | `ecommerce-product-pricing-icp-qualifier` | RichAPI, OpenRouter | E-Commerce Store URL, Your Monthly Service Fee (USD) |

## Templates that need only RichAPI

| Template | Key | Keys needed | Inputs |
|---|---|---|---|
| Enrich Any URL to Find Name, Role, Company & Email | `enrich-any-url-name-role-company-email` | RichAPI | Company URL, First Name, Last Name, Company Name, Company LinkedIn URL |
| Convert Personal Emails to Work Emails | `convert-personal-emails-to-work-emails` | RichAPI | Personal Email |

## Templates that need more keys

| Template | Key | Keys needed | Inputs |
|---|---|---|---|
| Identify Website Visitors for Warm Outbound (RB2B) | `identify-website-visitors-rb2b-warm-outbound` | RichAPI, OpenRouter, lemlist | Visitor LinkedIn URL, First Name, Last Name, Company Domain, Visited Page URL, Lemlist Campaign ID, Company LinkedIn URL |
| Find & Outreach to Companies Hiring Your ICP | `find-outreach-companies-hiring-icp` | RichAPI, OpenRouter, Instantly | Target Job Title Keyword, Target Location, Instantly Campaign ID, Job Search Limit |
| Prep Prospect CSV Data for Smartlead Campaign | `prep-prospect-csv-for-smartlead-campaign` | RichAPI, OpenRouter, Smartlead | First Name, Last Name, Work Email, Raw Company Name, Raw Website URL, Smartlead Campaign ID |
| Scrape Viral LinkedIn Post Comments to HeyReach | `scrape-viral-linkedin-post-comments-heyreach` | RichAPI, OpenRouter, HeyReach | LinkedIn Post URL, ICP Qualification Criteria, HeyReach Campaign ID, Comment Limit, HeyReach LinkedIn Account ID |
| Build Account List & Score (Firmographic + Technographic) | `build-account-list-score-firmographic-technographic` | RichAPI, AI-Ark | Target Industry, Company Domain, Required Tech Signal, Target Job Title, Lead Search Limit, Company LinkedIn URL |
| Customer Champion Job Change Tracker | `customer-champion-job-change-tracker` | RichAPI, Slack | LinkedIn URL, Recorded Company, Recorded Title, Slack Alert Channel ID |
| Check If HubSpot Contacts Changed Jobs | `check-hubspot-contacts-changed-jobs` | RichAPI, HubSpot | HubSpot Contact ID, LinkedIn Profile URL, Recorded CRM Company, Recorded CRM Job Title |
| Enrich Pipedrive Person & Organization | `enrich-pipedrive-person-organization` | RichAPI, Pipedrive | Pipedrive Person ID, Pipedrive Organization ID, LinkedIn Profile URL, Company LinkedIn URL |
| Streamline Multi-Threading After Gong Sales Calls | `streamline-multi-threading-gong-sales-calls` | RichAPI, OpenRouter, Gong, Slack | Gong Call ID, Account Company Name, Deal Room Slack Channel ID |
| Onboard New Hires Table (Google Sheets) | `onboard-new-hires-google-sheets` | RichAPI, OpenRouter, Google Sheets | New Hire Name, LinkedIn Profile URL, Role Title, Start Date, Google Spreadsheet ID |
| Recruit Sales Managers & Decision Makers | `recruit-sales-managers-decision-makers` | RichAPI, OpenRouter, AI-Ark | Target Role Title, Target Location, Opportunity Pitch, Lead Search Limit |
| Salesforce CRM Reengagement Table | `salesforce-crm-reengagement-table` | RichAPI, OpenRouter, Salesforce | Salesforce Record ID, Salesforce Object Type, Contact Email, Company Domain, Last Activity Date, Company LinkedIn URL |
| Generate Leads from Closed Deals (Salesforce) | `salesforce-generate-leads-from-closed-deals` | RichAPI, OpenRouter, Salesforce | Opportunity ID, Salesforce Object Type, Company LinkedIn URL, Target Stakeholder Role, Lead Source |
| Sync HubSpot Contacts to Salesforce | `sync-hubspot-to-salesforce` | RichAPI, OpenRouter, HubSpot, Salesforce | HubSpot Contact ID, Work Email, First Name, Last Name, Company LinkedIn URL |
| Gong Call Transcripts to Salesforce Update | `gong-transcripts-salesforce-update` | OpenRouter, Gong, Salesforce, Slack | Gong Call ID, Salesforce Opportunity ID, Salesforce Object Type, Deal Room Slack Channel |
| Automate Account Research Summaries to Google Docs & Slack | `automate-account-research-google-docs-slack` | RichAPI, OpenRouter, Google Docs, Slack | Company Name, Company LinkedIn URL, Website URL, Slack Channel ID |
| Enrich New Intercom Support Tickets | `enrich-new-intercom-support-tickets` | RichAPI, OpenRouter, Intercom | Intercom Conversation ID, Intercom Contact ID, Customer Email, Company LinkedIn URL, Intercom Admin ID |
| Automate QA for Intercom Support Tickets | `automate-qa-intercom-support-tickets` | OpenRouter, Intercom, Slack | Intercom Conversation ID, Intercom Contact ID, Intercom QA Escalation Tag ID, Support QA Slack Channel |
| Automate Help Article Drafts from Intercom Tickets | `automate-intercom-help-article-drafts` | OpenRouter, Intercom, Google Docs, Slack | Intercom Conversation ID, Product Area, Docs Review Slack Channel |
| Enrich, Classify & Route Typeform Leads | `enrich-classify-route-typeform-leads` | RichAPI, OpenRouter, Slack | Respondent Email, Full Name, Company LinkedIn URL, Typeform Use Case Answer, Sales Routing Slack Channel |
| Score Typeform Submissions & Personalize Follow-Up | `score-typeform-submissions-personalized-followup` | RichAPI, OpenRouter, lemlist | Respondent Email, First Name, Last Name, Company LinkedIn URL, Typeform Answers JSON, Lemlist Campaign ID |
| Recruit GitHub Contributors via GitHub REST HTTP | `recruit-github-contributors-rest-http` | OpenRouter, Slack | GitHub Username, Target Engineering Role, Recruiting Slack Channel |
| Find Key Decision Makers from Website URL | `find-key-decision-makers-from-website` | RichAPI, AI-Ark | Company Website URL, Target Decision Maker Title, Target Seniority Level, Max Contacts per Account |
| Find Champions at Target Accounts from Domain | `find-champions-at-target-accounts` | RichAPI, OpenRouter, AI-Ark | Target Account URL, Champion Role Title, Lead Search Limit |
| Contact Companies of Former Employees (Backfill Play) | `contact-companies-of-former-employees` | RichAPI, OpenRouter, AI-Ark | Departed Employee Role, Backfill Buyer Title, Target Industry, Lead Search Limit |
| Personalize Outbound to Former Bosses of Job Movers | `personalize-outbound-to-former-bosses` | RichAPI, OpenRouter, AI-Ark | Job Mover Title, Former Leader Title, Former Leader Seniority, Lead Search Limit |
| Find Recently Hired Decision Makers at Companies | `find-recently-hired-decision-makers` | RichAPI, OpenRouter, AI-Ark | Target Company Domain, Decision Maker Title, Seniority Level, Max Leads |
| Warm Intros to ICP Accounts via Close Contacts | `warm-intros-through-close-contacts` | RichAPI, OpenRouter, AI-Ark | Close Contact Name, Close Contact LinkedIn URL, Target Buyer Role, Your ICP Criteria, Buyer Search Limit |
| Personalize Emails by Company Target Personas | `personalize-emails-by-target-personas` | RichAPI, OpenRouter, AI-Ark | Company Website URL, Target Prospect Role, Lead Search Limit, Your Value Proposition |
| Write Permissionless Value Messages to B2B SaaS | `write-permissionless-value-messages-b2b-saas` | RichAPI, OpenRouter, AI-Ark | Company Website URL, Decision Maker Role, Contact Limit, Your Expertise / Offer |
| Find Company Lookalikes from HubSpot | `find-company-lookalikes-from-hubspot` | RichAPI, OpenRouter, AI-Ark, HubSpot | HubSpot Company ID, Target Buyer Role, Lookalike Contact Limit |
