#!/bin/bash

# Test the Encode URI Components endpoint
# This script can be used to manually test the implementation once the server is running

BASE_URL="http://localhost:8080/api/v1/custom-functions"

echo "Testing Encode URI Components Function"
echo "========================================"

# Test 1: Basic string with space
echo -e "\nTest 1: Basic string with space"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "hello world"}' \
  | jq .

# Test 2: Email address
echo -e "\nTest 2: Email address"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "user@example.com"}' \
  | jq .

# Test 3: Special characters
echo -e "\nTest 3: Special characters"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "100% discount!"}' \
  | jq .

# Test 4: Query string
echo -e "\nTest 4: Query string"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "name=John Doe&email=j@d.com"}' \
  | jq .

# Test 5: Unicode
echo -e "\nTest 5: Unicode characters"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "café ☕"}' \
  | jq .

# Test 6: Empty string (should fail)
echo -e "\nTest 6: Empty string (should fail with 400)"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": ""}' \
  | jq .

# Test 7: Whitespace only (should fail)
echo -e "\nTest 7: Whitespace only (should fail with 400)"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "   "}' \
  | jq .

# Test 8: Leading/trailing whitespace
echo -e "\nTest 8: Leading/trailing whitespace (should be trimmed)"
curl -X POST "$BASE_URL/encode-uri-components" \
  -H "Content-Type: application/json" \
  -d '{"value": "  hello world  "}' \
  | jq .

echo -e "\n\nAll tests completed!"
