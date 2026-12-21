#!/bin/bash

# Test script for Normalize Phone Number API
# Endpoint: POST /api/v1/custom-functions/normalize-phone-number

BASE_URL="http://localhost:8080/api/v1/custom-functions/normalize-phone-number"

echo "=================================="
echo "Normalize Phone Number API Tests"
echo "=================================="
echo ""

# Test 1: US mobile number with country code
echo "Test 1: US mobile number with country code"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+1 415-555-2671"
  }' | jq '.'
echo -e "\n---\n"

# Test 2: US number without country code (using default US)
echo "Test 2: US number without country code (using default US)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "(650) 253-0000"
  }' | jq '.'
echo -e "\n---\n"

# Test 3: US number with explicit country code
echo "Test 3: US number with explicit country code"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "(415) 555-2671",
    "country_code": "US"
  }' | jq '.'
echo -e "\n---\n"

# Test 4: UK mobile number
echo "Test 4: UK mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "07911 123456",
    "country_code": "GB"
  }' | jq '.'
echo -e "\n---\n"

# Test 5: UK landline with country code
echo "Test 5: UK landline with country code"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+44 20 7946 0958"
  }' | jq '.'
echo -e "\n---\n"

# Test 6: US toll-free number
echo "Test 6: US toll-free number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "1-800-555-1234"
  }' | jq '.'
echo -e "\n---\n"

# Test 7: Invalid phone number (too short)
echo "Test 7: Invalid phone number (too short)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "123"
  }' | jq '.'
echo -e "\n---\n"

# Test 8: Number too short for US
echo "Test 8: Number too short for US"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "555-1234",
    "country_code": "US"
  }' | jq '.'
echo -e "\n---\n"

# Test 9: Indian mobile number
echo "Test 9: Indian mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+91 98765 43210"
  }' | jq '.'
echo -e "\n---\n"

# Test 10: Number with extension (extension ignored)
echo "Test 10: Number with extension (extension ignored)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "415-555-2671 ext. 123"
  }' | jq '.'
echo -e "\n---\n"

# Test 11: Australian mobile number
echo "Test 11: Australian mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "0412 345 678",
    "country_code": "AU"
  }' | jq '.'
echo -e "\n---\n"

# Test 12: German mobile number
echo "Test 12: German mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+49 151 12345678"
  }' | jq '.'
echo -e "\n---\n"

# Test 13: Canadian number (same country code as US)
echo "Test 13: Canadian number (same country code as US)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+1 416-555-0199",
    "country_code": "CA"
  }' | jq '.'
echo -e "\n---\n"

# Test 14: Number with dots as separator
echo "Test 14: Number with dots as separator"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+1.415.555.2671"
  }' | jq '.'
echo -e "\n---\n"

# Test 15: Number with no separators
echo "Test 15: Number with no separators"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+14155552671"
  }' | jq '.'
echo -e "\n---\n"

# Test 16: Number with mixed separators
echo "Test 16: Number with mixed separators"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+1 (415) 555-2671"
  }' | jq '.'
echo -e "\n---\n"

# Test 17: Empty phone number (should return error)
echo "Test 17: Empty phone number (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": ""
  }' | jq '.'
echo -e "\n---\n"

# Test 18: Whitespace only phone number (should return error)
echo "Test 18: Whitespace only phone number (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "   "
  }' | jq '.'
echo -e "\n---\n"

# Test 19: Invalid country code (3 characters)
echo "Test 19: Invalid country code (3 characters)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "415-555-2671",
    "country_code": "USA"
  }' | jq '.'
echo -e "\n---\n"

# Test 20: Invalid country code (1 character)
echo "Test 20: Invalid country code (1 character)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "415-555-2671",
    "country_code": "U"
  }' | jq '.'
echo -e "\n---\n"

# Test 21: French mobile number
echo "Test 21: French mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+33 6 12 34 56 78"
  }' | jq '.'
echo -e "\n---\n"

# Test 22: Japanese mobile number
echo "Test 22: Japanese mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+81 90-1234-5678"
  }' | jq '.'
echo -e "\n---\n"

# Test 23: Brazilian mobile number
echo "Test 23: Brazilian mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+55 11 98765-4321"
  }' | jq '.'
echo -e "\n---\n"

# Test 24: Number with leading zeros
echo "Test 24: Number with leading zeros"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "00 1 415 555 2671"
  }' | jq '.'
echo -e "\n---\n"

# Test 25: Possible but not valid number
echo "Test 25: Possible but not valid number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+1 415-000-0000"
  }' | jq '.'
echo -e "\n---\n"

# Test 26: US 888 toll-free number
echo "Test 26: US 888 toll-free number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "888-555-1234"
  }' | jq '.'
echo -e "\n---\n"

# Test 27: US 877 toll-free number
echo "Test 27: US 877 toll-free number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "1-877-555-1234"
  }' | jq '.'
echo -e "\n---\n"

# Test 28: Chinese mobile number
echo "Test 28: Chinese mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+86 138 0013 8000"
  }' | jq '.'
echo -e "\n---\n"

# Test 29: Singapore mobile number
echo "Test 29: Singapore mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+65 9123 4567"
  }' | jq '.'
echo -e "\n---\n"

# Test 30: Mexican mobile number
echo "Test 30: Mexican mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+52 55 1234 5678"
  }' | jq '.'
echo -e "\n---\n"

# Test 31: Netherlands mobile number
echo "Test 31: Netherlands mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+31 6 12345678"
  }' | jq '.'
echo -e "\n---\n"

# Test 32: Spanish mobile number
echo "Test 32: Spanish mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+34 612 34 56 78"
  }' | jq '.'
echo -e "\n---\n"

# Test 33: Italian mobile number
echo "Test 33: Italian mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+39 312 345 6789"
  }' | jq '.'
echo -e "\n---\n"

# Test 34: Lowercase country code
echo "Test 34: Lowercase country code (should work)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "07911 123456",
    "country_code": "gb"
  }' | jq '.'
echo -e "\n---\n"

# Test 35: Phone number with spaces trimmed
echo "Test 35: Phone number with spaces trimmed"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "  +1 415-555-2671  "
  }' | jq '.'
echo -e "\n---\n"

# Test 36: Very long invalid number
echo "Test 36: Very long invalid number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "123456789012345678901234567890"
  }' | jq '.'
echo -e "\n---\n"

# Test 37: Vanity number with letters (letters converted to digits)
echo "Test 37: Vanity number with letters (1-800-FLOWERS -> 1-800-356-9377)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "1-800-FLOWERS"
  }' | jq '.'
echo -e "\n---\n"

# Test 38: Emergency number (may not validate)
echo "Test 38: Emergency number (may not validate)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "911",
    "country_code": "US"
  }' | jq '.'
echo -e "\n---\n"

# Test 39: South African mobile number
echo "Test 39: South African mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+27 82 123 4567"
  }' | jq '.'
echo -e "\n---\n"

# Test 40: UAE mobile number
echo "Test 40: UAE mobile number"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "+971 50 123 4567"
  }' | jq '.'
echo -e "\n---\n"

# Test 41: Indian mobile number WITHOUT country code (auto-detection)
echo "Test 41: Indian mobile number without country code (should detect as IN, not US)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "9414011111"
  }' | jq '.'
echo -e "\n---\n"

# Test 42: Another Indian mobile number without country code (starts with 9)
echo "Test 42: Indian mobile (9245211111) without country code"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "9245211111"
  }' | jq '.'
echo -e "\n---\n"

# Test 43: Indian mobile starting with 8
echo "Test 43: Indian mobile starting with 8"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "8888888888"
  }' | jq '.'
echo -e "\n---\n"

# Test 44: Indian mobile starting with 7
echo "Test 44: Indian mobile starting with 7"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "7777777777"
  }' | jq '.'
echo -e "\n---\n"

# Test 45: Indian mobile starting with 6
echo "Test 45: Indian mobile starting with 6"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "6666666666"
  }' | jq '.'
echo -e "\n---\n"

# Test 46: Indian mobile with spaces but no country code
echo "Test 46: Indian mobile with spaces (no country code)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "98765 43210"
  }' | jq '.'
echo -e "\n---\n"

# Test 47: Indian mobile with explicit IN country code
echo "Test 47: Indian mobile with explicit IN country code"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "9414011111",
    "country_code": "IN"
  }' | jq '.'
echo -e "\n---\n"

# Test 48: Pakistani mobile without country code
echo "Test 48: Pakistani mobile (should detect as PK)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "3001234567"
  }' | jq '.'
echo -e "\n---\n"

# Test 49: Bangladesh mobile without country code
echo "Test 49: Bangladesh mobile (should detect as BD)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "01712345678"
  }' | jq '.'
echo -e "\n---\n"

# Test 50: Philippine mobile without country code
echo "Test 50: Philippine mobile (should detect as PH)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "phone_number": "09171234567"
  }' | jq '.'
echo -e "\n---\n"

echo "=================================="
echo "All tests completed!"
echo "=================================="
