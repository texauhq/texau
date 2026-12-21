#!/bin/bash

# Test the Find Sitemap URLs endpoint
# This script can be used to manually test the implementation once the server is running

BASE_URL="http://localhost:8080/api/v1/custom-functions"

echo "Testing Find Sitemap URLs Function"
echo "===================================="

# Test 1: Basic domain (get all URLs) - Using a real site
echo -e "\nTest 1: Basic domain - get all URLs (anthropic.com)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com"}' \
  | jq .

# Test 2: Domain with https protocol
echo -e "\nTest 2: Domain with HTTPS protocol (stackoverflow.com)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "https://stackoverflow.com"}' \
  | jq . | head -30

# Test 3: Filter by single keyword
echo -e "\nTest 3: Filter by single keyword (blog)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "blog"}' \
  | jq .

# Test 4: Filter by multiple keywords
echo -e "\nTest 4: Filter by multiple keywords"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "about,blog,careers"}' \
  | jq .

# Test 5: Exact match enabled
echo -e "\nTest 5: Exact match on last URL segment"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "about", "exact_match": true}' \
  | jq .

# Test 6: Exact match disabled (default)
echo -e "\nTest 6: Exact match disabled (matches anywhere)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "research", "exact_match": false}' \
  | jq .

# Test 7: Real website - GitHub
echo -e "\nTest 7: Real website - GitHub"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "github.com"}' \
  | jq .

# Test 8: Real website with keywords - GitHub blog
echo -e "\nTest 8: Real website with keywords - GitHub blog"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "github.com", "keywords": "blog"}' \
  | jq .

# Test 9: Domain with www
echo -e "\nTest 9: Domain with www prefix"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "www.npmjs.com"}' \
  | jq . | head -30

# Test 10: Missing domain (should fail)
echo -e "\nTest 10: Missing domain (should fail with 400)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"keywords": "blog"}' \
  | jq .

# Test 11: Empty domain (should fail)
echo -e "\nTest 11: Empty domain (should fail with 400)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": ""}' \
  | jq .

# Test 12: Invalid domain format (should fail)
echo -e "\nTest 12: Invalid domain format (should fail with 400)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "not a valid domain!!!"}' \
  | jq .

# Test 13: Domain without sitemap (should return 404)
echo -e "\nTest 13: Domain without sitemap (should return 404)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "example.com"}' \
  | jq .

# Test 14: Keywords with whitespace (should be trimmed)
echo -e "\nTest 14: Keywords with whitespace (should be trimmed)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": " blog , about , news "}' \
  | jq .

# Test 15: Empty keywords (no filtering)
echo -e "\nTest 15: Empty keywords (no filtering)"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": ""}' \
  | jq . | head -30

# Test 16: Case-insensitive keyword matching
echo -e "\nTest 16: Case-insensitive keyword matching"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "BLOG,About,NEWS"}' \
  | jq .

# Test 17: Real website - Medium
echo -e "\nTest 17: Real website - Medium"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "medium.com"}' \
  | jq . | head -50

# Test 18: Keyword that won't match anything
echo -e "\nTest 18: Keyword that won't match anything"
curl -X POST "$BASE_URL/find-sitemap-urls" \
  -H "Content-Type: application/json" \
  -d '{"domain": "anthropic.com", "keywords": "xyznonexistentkeyword123"}' \
  | jq .

echo -e "\n\nAll tests completed!"
echo -e "\nNote: Some tests may fail if the target domains don't have sitemaps"
echo -e "or if you're not connected to the internet."
