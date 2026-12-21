# Mock Mode - Complete Guide
**Goal: Stop sending development runs to paid provider APIs**

## Table of Contents
1. [Quick Start](#quick-start)
2. [The Problem](#the-problem)
3. [The Solution](#the-solution)
4. [Configuration Modes](#configuration-modes)
5. [Use Cases](#use-cases)
6. [How It Works](#how-it-works)
7. [Features](#features)
8. [Examples](#examples)
9. [Troubleshooting](#troubleshooting)

---

## Quick Start

### Run development without paid provider calls

**Development (Mock Everything):**
```bash
# .env
MOCK_MODE_STRATEGY=full
```
**Result:** No provider requests, local answers only ✅

**Staging (Mock Most, Test Critical):**
```bash
# .env
MOCK_MODE_STRATEGY=partial
MOCK_MODE_EXCLUDED_ACTION_IDS=payment_action,email_action
```
**Result:** ~95% of calls answered locally, critical paths tested ✅

**Production (Use Real APIs):**
```bash
# .env
MOCK_MODE_STRATEGY=off
```
**Result:** Real APIs, full production behavior ✅

---

## The Problem

### Without Mock Mode:
```
Development Testing (Daily):
├── 50 workflow test runs
├── Each workflow has 10 API calls
├── = 500 API calls/day
│
├── Enrichment: 200 calls/day
├── Model: 150 calls/day
├── Email lookup: 100 calls/day
├── Other: 50 calls/day
│
└── TOTAL: 500 provider calls/day

Just for DEVELOPMENT testing!
```

### With Mock Mode:
```
Development Testing (Daily):
├── 50 workflow test runs
├── Each workflow has 10 API calls
├── = 500 API calls/day
│
└── TOTAL: 500 calls/day answered locally ✅

All API calls return intelligent mock data!
```

---

## The Solution

Mock Mode intercepts external API calls and returns **smart, dynamic mock data** based on:
1. **Database schemas** (`OutputParameterSchema` from ActionRegistry)
2. **Input parameters** (deterministic - same input = same output)
3. **AI model types** (GPT-4 vs Claude vs Gemini)
4. **Field name patterns** (email, URL, phone, etc.)

**Key Benefits:**
- ✅ **No provider requests** in development
- ✅ **Fast execution** (2-10ms vs 500-2000ms)
- ✅ **Reproducible** (same inputs = same mocks)
- ✅ **Flexible** (mock everything OR selective)
- ✅ **Smart** (schema-aware, not static fixtures)

---

## Configuration Modes

Mock Mode supports **3 simple configuration modes**:

### Mode 1: FULL (Save 100%)
**When:** Development, local testing
**Goal:** Answer every call locally

```bash
MOCK_MODE_STRATEGY=full
```

**Behavior:**
- ✅ All actions → Mock data
- ✅ All waterfalls → Mock data
- ✅ All AI prompts → Mock data
- **Cost: no provider requests**

---

### Mode 2: PARTIAL (Save 90-95%)
**When:** Staging, pre-production testing
**Goal:** Mock most things, test critical paths with real APIs

```bash
MOCK_MODE_STRATEGY=partial
MOCK_MODE_EXCLUDED_ACTION_IDS=payment_id,billing_id,email_id
MOCK_MODE_EXCLUDED_PROMPT_IDS=customer_facing_ai_id
```

**Behavior:**
- ❌ payment_id → Real API (excluded)
- ❌ billing_id → Real API (excluded)
- ❌ email_id → Real API (excluded)
- ❌ customer_facing_ai_id → Real API (excluded)
- ✅ Everything else → Mock data
- **Cost: about 5% of calls leave the machine**

---

### Mode 3: OFF (Production Default)
**When:** Production, real customer workflows
**Goal:** Use all real APIs

```bash
MOCK_MODE_STRATEGY=off
```

**Behavior:**
- ❌ All actions → Real APIs
- ❌ All waterfalls → Real APIs
- ❌ All AI prompts → Real APIs
- **Provider calls: real APIs**

---

## Use Cases

### Use Case 1: Development (Full Mock)
**Scenario:** Developers testing workflow logic locally

**Configuration:**
```bash
MOCK_MODE_STRATEGY=full
```

**Benefits:**
- No provider requests for enrichment, email lookup, or models
- Fast execution (no network delays)
- Work offline
- Reproducible tests

**Savings:** 100% of provider calls answered locally

---

### Use Case 2: Staging (Selective Testing)
**Scenario:** QA testing before production

**Configuration:**
```bash
MOCK_MODE_STRATEGY=partial
MOCK_MODE_EXCLUDED_ACTION_IDS=stripe_payment,sendgrid_email,hubspot_sync
```

**Benefits:**
- Most provider calls answered locally
- Critical payment/email paths tested with real APIs
- Balance between cost and confidence

**Savings:** about 95% of calls answered locally

---

### Use Case 3: Load Testing
**Scenario:** Testing system capacity

**Configuration:**
```bash
MOCK_MODE_STRATEGY=full
```

**Benefits:**
- Test pure system performance
- No external API rate limits
- No provider requests during load tests
- Isolate internal bottlenecks

**Savings:** 100% during load tests

---

### Use Case 4: Demo/Preview
**Scenario:** Sales demo or customer preview

**Configuration:**
```bash
MOCK_MODE_STRATEGY=full
```

**Benefits:**
- Show workflows without consuming credits
- Predictable, clean mock data
- No risk of hitting rate limits
- Fast execution for demos

**Savings:** 100% during demos

---

## How It Works

### Architecture

```
┌─────────────────────────────────────────────────────────────┐
│ Workflow Execution Request                                   │
└─────────────────────────────────────────────────────────────┘
                         ↓
┌─────────────────────────────────────────────────────────────┐
│ Check: ENABLE_MOCK_MODE = true?                             │
└─────────────────────────────────────────────────────────────┘
         ↓ YES                                    ↓ NO
┌─────────────────────┐                ┌─────────────────────┐
│ shouldUseMockMode()  │                │ Execute Real API    │
│ - Check strategy     │                │ Return Real Data    │
│ - Check ID in list   │                └─────────────────────┘
└─────────────────────┘
         ↓
    ┌────────┴────────┐
    ↓ Mock           ↓ Real
┌─────────────┐  ┌──────────────┐
│ For Actions │  │ Execute Real │
└─────────────┘  │ API Call     │
    ↓            └──────────────┘
┌──────────────────────────────┐
│ Check: Has OutputParameter   │
│ Schema in ActionRegistry?    │
└──────────────────────────────┘
    ↓ YES           ↓ NO
┌────────────┐  ┌──────────────┐
│ Generate   │  │ Generate     │
│ Schema-    │  │ Generic Mock │
│ Based Mock │  │ (+ helpful   │
│            │  │  note msg)   │
└────────────┘  └──────────────┘
         ↓
┌─────────────────────────────────────────────────────────────┐
│ Return Mock Response                                         │
│ - Includes: "mock_data": true                               │
│ - Includes: "mock_hash": "abc123"                           │
│ - Includes: "mock_schema_based": true (if using schema)     │
└─────────────────────────────────────────────────────────────┘
```

### For AI Requests

```
┌─────────────────────────────────────────────────────────────┐
│ AI Prompt Execution Request                                  │
└─────────────────────────────────────────────────────────────┘
                         ↓
┌─────────────────────────────────────────────────────────────┐
│ shouldUseMockMode(promptID)?                                 │
└─────────────────────────────────────────────────────────────┘
         ↓ Mock                              ↓ Real
┌──────────────────────────┐    ┌──────────────────────────┐
│ Detect AI Model:          │    │ Call Real AI API         │
│ - GPT-4                   │    │ - OpenAI                 │
│ - GPT-3.5                 │    │ - Anthropic              │
│ - Claude 3 Opus           │    │ - Google                 │
│ - Claude 3 Sonnet         │    └──────────────────────────┘
│ - Gemini Pro              │
└──────────────────────────┘
         ↓
┌──────────────────────────────────────────────────────────────┐
│ Generate Model-Specific Mock                                  │
│ - GPT-4: 150 prompt + 100 completion tokens                  │
│ - Claude Opus: 200 input + 150 output tokens                 │
│ - Content whitelists prompt excerpt + model + hash             │
└──────────────────────────────────────────────────────────────┘
```

---

## Features

### Three-Tier Mock Strategy

Mock mode uses a **clean, maintainable three-tier approach**:

1. **Schema-Based for Actions** - Generic, works for every provider
2. **Model-Specific for AI** - Tailored responses for GPT-4, Claude, Gemini
3. **Schema-Based for Waterfalls** - Reuses action logic

**No hardcoded providers!** Adding a new API provider just requires adding its schema to the database.

---

### 1. Schema-Based Mock Generation (Smart!)

**How it works:**
1. Reads `OutputParameterSchema` from ActionRegistry database
2. Generates mock data matching the exact schema structure
3. Supports nested objects, arrays, and complex types
4. Falls back to generic mock if no schema (with helpful note to add schema)

**Example:**

**Schema in DB:**
```json
{
  "email": "string",
  "full_name": "string",
  "company": {
    "name": "string",
    "domain": "string",
    "employee_count": "number"
  },
  "social_profiles": ["object"]
}
```

**Generated Mock:**
```json
{
  "email": "john.doe+mock8a3f@acme.com",
  "full_name": "Mock Full_name 8a3f",
  "company": {
    "name": "Mock Corp 8a3f",
    "domain": "mock_8a3f2e1d.com",
    "employee_count": 42
  },
  "social_profiles": [
    {"platform": "linkedin", "url": "https://example.com/mock_8a3f2e1d"}
  ],
  "mock_data": true,
  "mock_schema_based": true,
  "mock_hash": "8a3f2e1d"
}
```

---

### 2. Model-Specific AI Mocking

**Supports:**
- OpenAI (GPT-4, GPT-3.5)
- Anthropic (Claude 3 Opus, Sonnet, Claude 2)
- Google Gemini (Pro, etc.)

**Different models = Different behavior:**

| Model | Prompt Tokens | Completion Tokens | Response Style |
|-------|---------------|-------------------|----------------|
| GPT-4 | 150 | 100 | Detailed with prompt excerpt |
| GPT-3.5 | 100 | 75 | Moderate detail |
| Claude 3 Opus | 200 | 150 | Comprehensive analysis |
| Claude 3 Sonnet | 150 | 100 | Balanced |
| Gemini Pro | 120 | 80 | Structured |

---

### 3. Smart Field Detection (15+ Patterns)

Mock generator recognizes field names and generates realistic data:

| Pattern | Examples | Generated Value |
|---------|----------|-----------------|
| email | `email`, `user_email`, `contact_email` | `mock_abc123@example.com` |
| url/link | `profile_url`, `website_link` | `https://example.com/mock_abc123` |
| name/title | `full_name`, `job_title` | `Mock Full_name abc1` |
| id | `user_id`, `record_id` | `mock_user_id_abc12345` |
| phone | `phone`, `phone_number` | `+1-555-abc1-2345` |
| address | `street_address`, `location` | `abc1 Mock Street, MC abc12` |
| company | `company_name`, `organization` | `Mock Corp abc1` |
| boolean | `is_verified`, `has_access`, `active` | `true` |
| numeric | `count`, `score`, `rating` | `42` (deterministic) |
| date | `created_at`, `updated_date` | `2026-01-20T10:30:00Z` |

---

### 4. Deterministic Hashing

**How it works:**
- All input parameters are hashed (MD5)
- First 8 characters used as unique identifier
- **Same inputs → Same hash → Same mock data**

**Benefits:**
- Reproducible tests
- Can verify data consistency
- Easy to debug (hash in logs)

**Example:**
```json
Input: {"first_name": "John", "last_name": "Doe", "company": "Acme"}
Hash: a3f2e1d8
Output: {"email": "john.doe+mocka3f2@acme.com", "mock_hash": "a3f2e1d8"}

Same input again:
Hash: a3f2e1d8 (identical!)
Output: {"email": "john.doe+mocka3f2@acme.com", "mock_hash": "a3f2e1d8"}
```

---

### 5. Flexible Deployment Strategies

**Full Strategy:**
- Mock ALL APIs (save 100%)
- Default for development
- **Use when:** Local development, load testing, demos

**Partial Strategy:**
- Mock all EXCEPT excluded IDs
- Excluded IDs use real APIs
- **Use when:** Staging/QA, testing critical paths

**Off Strategy:**
- Use real APIs for everything
- **Use when:** Production

---

### 6. Consistency Guarantee

**Deterministic Mock Generation:**
- Same input → Same hash → Same mock data **every time**
- Run a workflow 100 times with same input = identical mock responses
- Perfect for reproducible testing and debugging
- Hash visible in response: `"mock_hash": "8a3f2e1d"`

---

## Examples

### Example 1: Person Enrichment (Schema-Based)

**Action Schema in DB:**
```json
{
  "person": {
    "email": "string",
    "name": "string",
    "title": "string",
    "company": {
      "name": "string"
    }
  }
}
```

**Input:**
```json
{
  "first_name": "Jane",
  "last_name": "Smith",
  "company": "TechCorp"
}
```

**Mock Output:**
```json
{
  "person": {
    "email": "jane.smith+mock5d8f@techcorp.com",
    "name": "Mock Name 5d8f",
    "title": "Mock Title 5d8f",
    "company": {
      "name": "Mock Corp 5d8f"
    }
  },
  "mock_data": true,
  "mock_schema_based": true,
  "mock_hash": "5d8f2a1c"
}
```

---

### Example 2: OpenAI GPT-4 (Model-Specific)

**Input:**
```json
{
  "model": "gpt-4",
  "messages": [
    {"role": "user", "content": "Explain quantum computing"}
  ]
}
```

**Mock Output:**
```json
{
  "id": "mock_openai_b7c9e4f1",
  "object": "chat.completion",
  "model": "gpt-4",
  "choices": [{
    "message": {
      "role": "assistant",
      "content": "Mock GPT-4 response to: Explain quantum computing [Model: gpt-4, Hash: b7c9e4f1]"
    },
    "finish_reason": "stop"
  }],
  "usage": {
    "prompt_tokens": 150,
    "completion_tokens": 100,
    "total_tokens": 250
  },
  "mock_data": true,
  "mock_model": "gpt-4",
  "mock_hash": "b7c9e4f1"
}
```

---

### Example 3: Strategy Comparison

**Setup:**
```bash
# action_1, action_2, action_3 exist in system
```

**Full Strategy:**
```bash
MOCK_MODE_STRATEGY=full
```
**Result:**
- action_1 → Mock ✅
- action_2 → Mock ✅
- action_3 → Mock ✅

**Partial Strategy:**
```bash
MOCK_MODE_STRATEGY=partial
MOCK_MODE_EXCLUDED_ACTION_IDS=action_2
```
**Result:**
- action_1 → Mock ✅
- action_2 → Real API ❌ (excluded)
- action_3 → Mock ✅

**Off Strategy:**
```bash
MOCK_MODE_STRATEGY=off
```
**Result:**
- action_1 → Real API ❌
- action_2 → Real API ❌
- action_3 → Real API ❌

---

## Troubleshooting

### Mock Mode Not Working?

**1. Check environment variable:**
```bash
echo $MOCK_MODE_STRATEGY
# Should print: full, partial, or off
```

**2. Check logs:**
```bash
grep "Mock mode enabled" workflow.log
```

Should see:
```
INFO: Mock mode enabled - generating schema-based mock data
  action_id: apollo_find_person
  mock_mode: true
```

**3. Check response:**
```json
{
  "mock_data": true,  // ← Should be present
  "mock_hash": "abc123"
}
```

---

### Wrong Strategy Behavior?

**Check strategy setting:**
```bash
echo $MOCK_MODE_STRATEGY
# Should print: full, partial, or off
```

**Check logs for strategy:**
```bash
grep "strategy" workflow.log
```

Should see:
```
DEBUG: Mock mode disabled - ID is excluded, using real API
  id: action_123
  type: action
  strategy: partial
  reason: id_excluded_using_real_api
```

---

### Mock Data Not Matching Schema?

**1. Check if schema exists:**
```bash
# In psql or DB tool
SELECT "OutputParameterSchema" FROM "ActionRegistry" WHERE id = 'your_action_id';
```

**2. Check logs:**
```bash
grep "schema" workflow.log
```

Should see:
```
DEBUG: Using output parameter schema for mock generation
  action_id: apollo_find_person
  schema_fields: 5
```

If you see "No output parameter schema found", the schema might be missing or empty in the database.

---

### IDs Not Being Excluded?

**1. Verify ID format:**
```bash
# IDs should match exactly (case-sensitive)
MOCK_MODE_EXCLUDED_ACTION_IDS=action-uuid-1234,action-uuid-5678
# NOT: "action-uuid-1234, action-uuid-5678" (extra spaces!)
```

**2. Check comma separation:**
```bash
# Correct:
MOCK_MODE_EXCLUDED_ACTION_IDS=id1,id2,id3

# Wrong:
MOCK_MODE_ACTION_IDS=id1, id2, id3  # Spaces will cause mismatch!
```

**3. Check logs:**
```bash
grep "not_in_inclusion_list\|found_in_exclusion_list" workflow.log
```

---

## Configuration Reference

### Environment Variables

| Variable | Type | Default | Description |
|----------|------|---------|-------------|
| `ENABLE_MOCK_MODE` | boolean | `false` | Global on/off switch |
| `MOCK_MODE_STRATEGY` | string | `blacklist` | `blacklist` or `whitelist` |
| `MOCK_MODE_ACTION_IDS` | string | `""` | Comma-separated action IDs |
| `MOCK_MODE_WATERFALL_IDS` | string | `""` | Comma-separated waterfall IDs |
| `MOCK_MODE_PROMPT_IDS` | string | `""` | Comma-separated prompt IDs |

---

## Call Volume Calculator

### Your current volume

**Fill in your numbers:**
```
Workflows tested per day: ______
Provider calls per workflow: ______

Calls per day = Workflows × Provider calls
```

### With full mock mode

```
Every one of those calls is answered on this machine.
No provider request leaves the process.
```

### Example

```
Workflows tested per day: 50
Provider calls per workflow: 10

WITHOUT mock mode:
50 × 10 = 500 provider calls/day

WITH mock mode (full):
500 calls/day answered locally

WITH mock mode (about 5% still call out):
about 25 provider calls/day, the rest answered locally
```

---

## Summary

**Goal:** Stop sending development runs to paid provider APIs

**Solution:** Mock Mode with 4 flexible configurations

**Modes:**
1. **Full Mock** - Save 100%
2. **Exclude (Blacklist)** - Save 90-99%
3. **Include (Whitelist)** - Save 30-70%
4. **Disabled** - Production default

**Features:**
- ✅ Schema-based mock generation
- ✅ Model-specific AI mocking
- ✅ Smart field detection (15+ patterns)
- ✅ Deterministic hashing
- ✅ Flexible strategies

**Quick Start:**
```bash
# Development
ENABLE_MOCK_MODE=true
MOCK_MODE_STRATEGY=blacklist
MOCK_MODE_ACTION_IDS=

# Restart workflow service
cd services/workflow
go run cmd/consumer/main.go

# Confirm the logs show mock responses instead of provider requests
```

---

**Questions?** Check logs for `"mock_mode"` messages or verify configuration in `.env` file.
