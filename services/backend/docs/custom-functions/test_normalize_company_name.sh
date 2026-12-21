#!/bin/bash

# Test script for Normalize Company Name API
# Endpoint: POST /api/v1/custom-functions/normalize-company-name

BASE_URL="http://localhost:8080/api/v1/custom-functions/normalize-company-name"

echo "===================================="
echo "Normalize Company Name API Tests"
echo "===================================="
echo ""

# Test 1: Remove common suffix (Inc) with case normalization
echo "Test 1: SALESFORCE INC → Salesforce"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "SALESFORCE INC"
  }' | jq '.'
echo -e "\n---\n"

# Test 2: Remove Corporation, preserve mixed case
echo "Test 2: McDonald'\''s Corporation → McDonald'\''s"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "McDonald'\''s Corporation"
  }' | jq '.'
echo -e "\n---\n"

# Test 3: Multiple suffixes with comma
echo "Test 3: Acme Industries, LLC, Inc. → Acme Industries"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Acme Industries, LLC, Inc."
  }' | jq '.'
echo -e "\n---\n"

# Test 4: All lowercase with case normalization
echo "Test 4: microsoft corporation → Microsoft"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "microsoft corporation"
  }' | jq '.'
echo -e "\n---\n"

# Test 5: Preserve acronym (IBM) in title case
echo "Test 5: IBM CLOUD SERVICES LLC → IBM Cloud Services"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "IBM CLOUD SERVICES LLC"
  }' | jq '.'
echo -e "\n---\n"

# Test 6: Emoji at start
echo "Test 6: 🚀 Tesla Inc → Tesla"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "🚀 Tesla Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 7: Emoji at end
echo "Test 7: SpaceX 🚀 → SpaceX"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "SpaceX 🚀"
  }' | jq '.'
echo -e "\n---\n"

# Test 8: Multiple emojis
echo "Test 8: 🎯💼 Startup Inc 🚀✨ → Startup"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "🎯💼 Startup Inc 🚀✨"
  }' | jq '.'
echo -e "\n---\n"

# Test 9: Special characters at start
echo "Test 9: ★ Premium Corp → Premium"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "★ Premium Corp"
  }' | jq '.'
echo -e "\n---\n"

# Test 10: Special characters at end
echo "Test 10: Elite Services ™ → Elite Services"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Elite Services ™"
  }' | jq '.'
echo -e "\n---\n"

# Test 11: Copyright symbol
echo "Test 11: © Copyright Inc → Copyright"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "© Copyright Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 12: Registered trademark
echo "Test 12: Nike® Inc → Nike"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Nike® Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 13: Ampersand (should preserve)
echo "Test 13: AT&T INC → AT&T"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "AT&T INC"
  }' | jq '.'
echo -e "\n---\n"

# Test 14: Hyphenated name (should preserve)
echo "Test 14: Coca-Cola Company → Coca-Cola"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Coca-Cola Company"
  }' | jq '.'
echo -e "\n---\n"

# Test 15: Parentheses in name (should preserve)
echo "Test 15: Company (Holdings) Ltd → Company (Holdings)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Company (Holdings) Ltd"
  }' | jq '.'
echo -e "\n---\n"

# Test 16: Exclamation marks
echo "Test 16: Yahoo! Inc → Yahoo!"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Yahoo! Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 17: Numbers in name
echo "Test 17: 3M Company → 3M"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "3M Company"
  }' | jq '.'
echo -e "\n---\n"

# Test 18: Leading dots/periods
echo "Test 18: ... Company Inc → Company"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "... Company Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 19: Trailing question marks
echo "Test 19: Confused Corp??? → Confused"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Confused Corp???"
  }' | jq '.'
echo -e "\n---\n"

# Test 20: Mixed special chars and emojis
echo "Test 20: ✨★ Magic Inc ®™ → Magic"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "✨★ Magic Inc ®™"
  }' | jq '.'
echo -e "\n---\n"

# Test 21: Unicode characters
echo "Test 21: Café Solutions Inc → Café Solutions"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Café Solutions Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 22: Japanese characters
echo "Test 22: トヨタ Inc → トヨタ"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "トヨタ Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 23: Chinese characters
echo "Test 23: 阿里巴巴 Corporation → 阿里巴巴"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "阿里巴巴 Corporation"
  }' | jq '.'
echo -e "\n---\n"

# Test 24: Empty company name (should return error)
echo "Test 24: Empty company name (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": ""
  }' | jq '.'
echo -e "\n---\n"

# Test 25: Whitespace only (should return error)
echo "Test 25: Whitespace only (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "   "
  }' | jq '.'
echo -e "\n---\n"

# Test 26: Only emojis (should return error after cleanup)
echo "Test 26: Only emojis 🚀💼✨ (should return error after cleanup)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "🚀💼✨"
  }' | jq '.'
echo -e "\n---\n"

# Test 27: International suffix (German AG)
echo "Test 27: Siemens AG → Siemens"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Siemens AG"
  }' | jq '.'
echo -e "\n---\n"

# Test 28: Spanish suffix
echo "Test 28: Telefonica S.A. → Telefonica"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Telefonica S.A."
  }' | jq '.'
echo -e "\n---\n"

# Test 29: Disable case normalization
echo "Test 29: TESLA INC (normalize_case: false) → TESLA"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "TESLA INC",
    "normalize_case": false
  }' | jq '.'
echo -e "\n---\n"

# Test 30: No changes needed
echo "Test 30: Apple → Apple (no changes)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "company_name": "Apple"
  }' | jq '.'
echo -e "\n---\n"

echo "===================================="
echo "All tests completed!"
echo "===================================="
