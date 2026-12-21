#!/bin/bash

# Manual test to verify multiple emails/URLs extraction
BASE_URL="http://localhost:8080/api/v1/custom-functions/extract-urls-emails"

echo "========================================="
echo "Testing Multiple Emails and URLs"
echo "========================================="
echo ""

# Test with the exact inputs mentioned in the issue
echo "Test 1: Row 5 - should extract 6 emails"
curl -s -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Emails: John.Doe@Example.com, jane_doe@example.org, SALES@company.co, founder@startup.ai, careers@startup.ai, support@texau.com"
  }' | jq -r '.emails | length as $count | "Email Count: \($count)", "Emails: \(.)"'
echo -e "\n"

echo "Test 2: Row 6 - should extract 3 emails"
curl -s -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Contact: support@texau.com, John.Doe@Example.com, jane_doe@example.org"
  }' | jq -r '.emails | length as $count | "Email Count: \($count)", "Emails: \(.)"'
echo -e "\n"

echo "Test 3: Row 9 - should extract 2 emails"
curl -s -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Reach out → founder@startup.ai | careers@startup.ai"
  }' | jq -r '.emails | length as $count | "Email Count: \($count)", "Emails: \(.)"'
echo -e "\n"

echo "Test 4: Multiple URLs"
curl -s -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Check docs at http://docs.example.com/path?ref=home#api and ftp://files.example.com and www.example.com"
  }' | jq -r '.urls | length as $count | "URL Count: \($count)", "URLs: \(.)"'
echo -e "\n"

echo "Test 5: Complex mixed content"
curl -s -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "text": "Contact us at support@texau.com or visit https://texau.com for details. Emails: John.Doe@Example.com, jane_doe@example.org, SALES@company.co"
  }' | jq '.'
echo -e "\n"
