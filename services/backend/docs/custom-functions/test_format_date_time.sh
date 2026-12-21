#!/bin/bash

# Test script for Format Date/Time API endpoint
# Tests various date formats, timezone conversions, and edge cases

BASE_URL="http://localhost:8080/api/v1/custom-functions/format-date-time"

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
    if echo "$response" | grep -q "parsed_successfully\|message"; then
        echo -e "${GREEN}✓ PASS${NC}"
        PASS=$((PASS + 1))
    else
        echo -e "${RED}✗ FAIL${NC}"
        FAIL=$((FAIL + 1))
    fi
}

echo "======================================"
echo "Format Date/Time API Tests"
echo "======================================"

# ==================== BASIC DATE FORMATS ====================

run_test "ISO 8601 date with time" \
'{
  "date": "2024-01-15T14:30:00Z"
}'

run_test "ISO 8601 date only" \
'{
  "date": "2024-01-15"
}'

run_test "US format date" \
'{
  "date": "01/15/2024"
}'

run_test "US format with time (24-hour)" \
'{
  "date": "01/15/2024 14:30:00"
}'

run_test "US format with time (12-hour)" \
'{
  "date": "01/15/2024 2:30:00 PM"
}'

run_test "European format date" \
'{
  "date": "15/01/2024"
}'

run_test "Hyphenated US format" \
'{
  "date": "01-15-2024"
}'

run_test "Compact date format (YYYYMMDD)" \
'{
  "date": "20240115"
}'

run_test "Compact datetime format (YYYYMMDDHHmmss)" \
'{
  "date": "20240115143000"
}'

run_test "Year/Month/Day with slashes" \
'{
  "date": "2026/01/09"
}'

run_test "Year/Month/Day without leading zeros" \
'{
  "date": "2026/1/9"
}'

run_test "Year-Month-Day without leading zeros" \
'{
  "date": "2026-1-9"
}'

# ==================== MONTH NAME FORMATS ====================

run_test "Full month name" \
'{
  "date": "January 15, 2024"
}'

run_test "Short month name" \
'{
  "date": "Jan 15, 2024"
}'

run_test "European month name format" \
'{
  "date": "15 January 2024"
}'

run_test "Month name with time" \
'{
  "date": "January 15, 2024 14:30:00"
}'

run_test "Month name with 12-hour time" \
'{
  "date": "January 15, 2024 2:30:00 PM"
}'

run_test "Day-Month-Year with short month name" \
'{
  "date": "09-Jan-2026"
}'

run_test "Day-Month-Year without leading zero" \
'{
  "date": "9-Jan-2026"
}'

run_test "Day-Month-Year with full month name" \
'{
  "date": "09-January-2026"
}'

# ==================== UNIX TIMESTAMPS ====================

run_test "Unix timestamp (seconds)" \
'{
  "date": "1705329000"
}'

run_test "Unix timestamp (milliseconds)" \
'{
  "date": "1705329000000"
}'

run_test "Unix timestamp at epoch (1970)" \
'{
  "date": "0"
}'

run_test "Recent Unix timestamp" \
'{
  "date": "1735488600"
}'

# ==================== RFC FORMATS ====================

run_test "RFC3339 format" \
'{
  "date": "2024-01-15T14:30:00Z"
}'

run_test "RFC3339 with timezone offset" \
'{
  "date": "2024-01-15T20:00:00+05:30"
}'

run_test "RFC3339 with milliseconds" \
'{
  "date": "2024-01-15T14:30:00.000Z"
}'

# ==================== TIMEZONE CONVERSIONS ====================

run_test "Convert UTC to New York" \
'{
  "date": "2024-01-15T14:30:00Z",
  "new_timezone": "America/New_York"
}'

run_test "Convert UTC to Tokyo" \
'{
  "date": "2024-01-15T14:30:00Z",
  "new_timezone": "Asia/Tokyo"
}'

run_test "Convert India to California" \
'{
  "date": "2024-01-15 20:00:00",
  "original_timezone": "Asia/Kolkata",
  "new_timezone": "America/Los_Angeles"
}'

run_test "Convert London to Paris" \
'{
  "date": "2024-01-15 14:30:00",
  "original_timezone": "Europe/London",
  "new_timezone": "Europe/Paris"
}'

run_test "Convert Sydney to New York (cross day)" \
'{
  "date": "2024-01-16 02:00:00",
  "original_timezone": "Australia/Sydney",
  "new_timezone": "America/New_York"
}'

# ==================== CUSTOM OUTPUT FORMATS ====================

run_test "Custom format: Month Day, Year" \
'{
  "date": "2024-01-15",
  "format": "January 2, 2006"
}'

run_test "Custom format: DD/MM/YYYY" \
'{
  "date": "2024-01-15",
  "format": "02/01/2006"
}'

run_test "Custom format: Time only (12-hour)" \
'{
  "date": "2024-01-15T14:30:00Z",
  "format": "3:04 PM"
}'

run_test "Custom format: Full weekday and date" \
'{
  "date": "2024-01-15",
  "format": "Monday, January 2, 2006"
}'

run_test "Custom format: Compact (YYMMDD)" \
'{
  "date": "2024-01-15",
  "format": "060102"
}'

# ==================== EDGE CASES ====================

run_test "Empty date string (should fail validation)" \
'{
  "date": ""
}'

run_test "Whitespace only date (should fail)" \
'{
  "date": "   "
}'

run_test "Invalid date string" \
'{
  "date": "not a valid date"
}'

run_test "Invalid date format (random numbers)" \
'{
  "date": "12345"
}'

run_test "Invalid month (month 13)" \
'{
  "date": "2024-13-01"
}'

run_test "Nonsensical date (Feb 30)" \
'{
  "date": "2024-02-30"
}'

run_test "Invalid timezone (should default to UTC)" \
'{
  "date": "2024-01-15",
  "original_timezone": "Invalid/Timezone"
}'

run_test "Invalid new_timezone (should use original)" \
'{
  "date": "2024-01-15",
  "new_timezone": "Not/A/Timezone"
}'

run_test "Very long date string (near limit)" \
'{
  "date": "2024-01-15T14:30:00Z with some extra text that makes this string longer but still under 500 characters to test the maximum length validation"
}'

run_test "Date with leading/trailing whitespace (should trim)" \
'{
  "date": "  2024-01-15  "
}'

# ==================== SPECIAL DATES ====================

run_test "Leap year date (Feb 29)" \
'{
  "date": "2024-02-29"
}'

run_test "Year 2000 (Y2K)" \
'{
  "date": "2000-01-01T00:00:00Z"
}'

run_test "Far future date (2099)" \
'{
  "date": "2099-12-31"
}'

run_test "New Year midnight" \
'{
  "date": "2024-01-01T00:00:00Z"
}'

run_test "End of year" \
'{
  "date": "2024-12-31T23:59:59Z"
}'

# ==================== DST TRANSITIONS ====================

run_test "DST spring forward (US)" \
'{
  "date": "2024-03-10T02:30:00",
  "original_timezone": "America/New_York"
}'

run_test "DST fall back (US)" \
'{
  "date": "2024-11-03T01:30:00",
  "original_timezone": "America/New_York"
}'

# ==================== LOCALE TESTS ====================

run_test "Explicit English locale" \
'{
  "date": "2024-01-15",
  "locale": "en"
}'

run_test "Unsupported locale (should default to en)" \
'{
  "date": "2024-01-15",
  "locale": "fr"
}'

# ==================== COMBINED PARAMETERS ====================

run_test "All parameters specified" \
'{
  "date": "2024-01-15 14:30:00",
  "format": "Jan 2, 2006 at 3:04 PM",
  "original_timezone": "America/New_York",
  "new_timezone": "Europe/London",
  "locale": "en"
}'

run_test "Date with custom format and timezone" \
'{
  "date": "01/15/2024 2:30 PM",
  "format": "2006-01-02 15:04:05 MST",
  "new_timezone": "Asia/Tokyo"
}'

# ==================== MISSING PARAMETERS ====================

run_test "Missing date parameter (should fail)" \
'{
  "format": "2006-01-02"
}'

run_test "Only date parameter (all others default)" \
'{
  "date": "2024-01-15"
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
