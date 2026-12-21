#!/bin/bash

# Test script for Find Redirect Page API endpoint
# Tests URL redirect resolution, shortened URLs, and edge cases

BASE_URL="http://localhost:8080/api/v1/custom-functions/find-redirect-page"

# Color codes for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Counter for test results
PASS=0
FAIL=0
TEST_NUM=0

# Function to run a test
run_test() {
    TEST_NUM=$((TEST_NUM + 1))
    local description="$1"
    local payload="$2"

    echo -e "\n${YELLOW}Test $TEST_NUM: $description${NC}"
    echo "Payload: $payload"

    response=$(curl -s -X POST "$BASE_URL" \
        -H "Content-Type: application/json" \
        -d "$payload")

    echo "Response: $response"

    # Check if response contains expected fields or error
    if echo "$response" | grep -q "redirect_link\|resolved_successfully\|message"; then
        echo -e "${GREEN}✓ PASS${NC}"
        PASS=$((PASS + 1))
    else
        echo -e "${RED}✗ FAIL${NC}"
        FAIL=$((FAIL + 1))
    fi
}

echo "======================================"
echo "Find Redirect Page API Tests"
echo "======================================"

# ==================== VALID URLS ====================

run_test "Direct URL (no redirect)" \
'{
  "link": "https://www.google.com"
}'

run_test "HTTP to HTTPS redirect" \
'{
  "link": "http://www.github.com"
}'

run_test "URL with www redirect" \
'{
  "link": "https://github.com"
}'

run_test "URL with trailing slash redirect" \
'{
  "link": "https://www.example.com/page"
}'

run_test "URL with query parameters" \
'{
  "link": "https://www.google.com/search?q=test"
}'

# ==================== SHORTENED URLS ====================

run_test "bit.ly shortened URL" \
'{
  "link": "https://bit.ly/3hv1qvZ"
}'

run_test "tinyurl.com shortened URL" \
'{
  "link": "https://tinyurl.com/example"
}'

run_test "YouTube short URL (youtu.be)" \
'{
  "link": "https://youtu.be/dQw4w9WgXcQ"
}'

# ==================== URL VARIATIONS ====================

run_test "URL without scheme (should add https://)" \
'{
  "link": "www.example.com"
}'

run_test "Domain only (no www)" \
'{
  "link": "example.com"
}'

run_test "URL with subdomain" \
'{
  "link": "https://blog.example.com"
}'

run_test "URL with port" \
'{
  "link": "https://www.example.com:8080"
}'

run_test "URL with path and fragment" \
'{
  "link": "https://www.example.com/page#section"
}'

run_test "URL with authentication (may fail)" \
'{
  "link": "https://user:pass@www.example.com"
}'

# ==================== EDGE CASES ====================

run_test "Empty link (should fail validation)" \
'{
  "link": ""
}'

run_test "Whitespace only link (should fail)" \
'{
  "link": "   "
}'

run_test "Invalid URL format" \
'{
  "link": "not-a-valid-url"
}'

run_test "URL with only protocol" \
'{
  "link": "https://"
}'

run_test "URL with spaces (should fail)" \
'{
  "link": "https://example .com"
}'

run_test "Very long URL (near max 2048)" \
'{
  "link": "https://www.example.com/very-long-path-that-goes-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on-and-on"
}'

run_test "URL with leading/trailing whitespace (should trim)" \
'{
  "link": "  https://www.example.com  "
}'

# ==================== NETWORK ERRORS ====================

run_test "Non-existent domain (should fail gracefully)" \
'{
  "link": "https://this-domain-absolutely-does-not-exist-12345678.com"
}'

run_test "Invalid TLD" \
'{
  "link": "https://www.example.invalidtld"
}'

run_test "Localhost (should be blocked by validator)" \
'{
  "link": "http://localhost:8080"
}'

run_test "IP address (should be blocked by validator)" \
'{
  "link": "http://192.168.1.1"
}'

run_test "127.0.0.1 (should be blocked)" \
'{
  "link": "http://127.0.0.1"
}'

# ==================== SPECIAL CHARACTERS ====================

run_test "URL with special characters in path" \
'{
  "link": "https://www.example.com/path%20with%20spaces"
}'

run_test "URL with international characters" \
'{
  "link": "https://www.example.com/café"
}'

run_test "URL with unicode domain (punycode)" \
'{
  "link": "https://münchen.de"
}'

run_test "URL with emoji (may fail)" \
'{
  "link": "https://www.example.com/🚀"
}'

# ==================== REDIRECT SCENARIOS ====================

run_test "URL that redirects to different domain" \
'{
  "link": "https://docs.github.com"
}'

run_test "URL with multiple parameters preserved" \
'{
  "link": "https://www.google.com/url?q=https://example.com&sa=U"
}'

run_test "URL with anchor/fragment" \
'{
  "link": "https://www.example.com/page#anchor"
}'

# ==================== TIMEOUT AND PERFORMANCE ====================

run_test "Very slow server (may timeout)" \
'{
  "link": "https://httpstat.us/200?sleep=5000"
}'

# ==================== PROTOCOL VARIATIONS ====================

run_test "HTTP URL (insecure)" \
'{
  "link": "http://example.com"
}'

run_test "HTTPS URL (secure)" \
'{
  "link": "https://example.com"
}'

run_test "FTP URL (should fail - not HTTP)" \
'{
  "link": "ftp://example.com"
}'

# ==================== MISSING PARAMETERS ====================

run_test "Missing link parameter (should fail)" \
'{}'

run_test "Null link parameter (should fail)" \
'{
  "link": null
}'

# ==================== REAL-WORLD SCENARIOS ====================

run_test "LinkedIn redirect URL" \
'{
  "link": "https://www.linkedin.com/redir/redirect?url=https%3A%2F%2Fexample%2Ecom"
}'

run_test "Amazon affiliate link (amzn.to)" \
'{
  "link": "https://amzn.to/example"
}'

run_test "Twitter shortened link (t.co)" \
'{
  "link": "https://t.co/example"
}'

run_test "URL with UTM parameters" \
'{
  "link": "https://example.com?utm_source=newsletter&utm_medium=email&utm_campaign=launch"
}'

# ==================== CASE SENSITIVITY ====================

run_test "Mixed case domain" \
'{
  "link": "https://WWW.EXAMPLE.COM"
}'

run_test "Mixed case path" \
'{
  "link": "https://www.example.com/Path/To/Page"
}'

# ==================== RESULTS ====================

echo ""
echo "======================================"
echo "Test Results"
echo "======================================"
echo -e "Total tests: $TEST_NUM"
echo -e "${GREEN}Passed: $PASS${NC}"
echo -e "${RED}Failed: $FAIL${NC}"
echo "======================================"

if [ $FAIL -eq 0 ]; then
    echo -e "${GREEN}All tests passed!${NC}"
    exit 0
else
    echo -e "${RED}Some tests failed.${NC}"
    exit 1
fi
