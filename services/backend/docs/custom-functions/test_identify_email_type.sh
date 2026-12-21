#!/bin/bash

# Test script for Identify Email Type custom function
# Usage: bash test_identify_email_type.sh

BASE_URL="http://localhost:8080/api/v1/custom-functions/identify-email-type"

echo "========================================="
echo "Testing Identify Email Type"
echo "========================================="
echo ""

# Test 1: Gmail personal email
echo "Test 1: Gmail personal email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "john.doe@gmail.com"
  }' | jq '.'
echo -e "\n"

# Test 2: Company email
echo "Test 2: Company email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "jane.smith@company.com"
  }' | jq '.'
echo -e "\n"

# Test 3: US Education email
echo "Test 3: US Education email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "student@university.edu"
  }' | jq '.'
echo -e "\n"

# Test 4: Hotmail with numbers in username
echo "Test 4: Hotmail with numbers in username"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "robert_williams123@hotmail.com"
  }' | jq '.'
echo -e "\n"

# Test 5: Yahoo international
echo "Test 5: Yahoo international"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@yahoo.co.uk"
  }' | jq '.'
echo -e "\n"

# Test 6: iCloud email
echo "Test 6: iCloud email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@icloud.com"
  }' | jq '.'
echo -e "\n"

# Test 7: UK University
echo "Test 7: UK University"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "professor@cambridge.ac.uk"
  }' | jq '.'
echo -e "\n"

# Test 8: Proton Mail
echo "Test 8: Proton Mail"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "secure.user@proton.me"
  }' | jq '.'
echo -e "\n"

# Test 9: Complex username with multiple separators
echo "Test 9: Complex username with multiple separators"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "first.middle.last+tag@company.com"
  }' | jq '.'
echo -e "\n"

# Test 10: AOL email
echo "Test 10: AOL email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@aol.com"
  }' | jq '.'
echo -e "\n"

# Test 11: Outlook email
echo "Test 11: Outlook email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "business@outlook.com"
  }' | jq '.'
echo -e "\n"

# Test 12: Yandex email
echo "Test 12: Yandex email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@yandex.ru"
  }' | jq '.'
echo -e "\n"

# Test 13: Australian University
echo "Test 13: Australian University"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "student@sydney.edu.au"
  }' | jq '.'
echo -e "\n"

# Test 14: Indian University
echo "Test 14: Indian University"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "researcher@iit.ac.in"
  }' | jq '.'
echo -e "\n"

# Test 15: Gmail with uppercase
echo "Test 15: Gmail with uppercase (should normalize)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "John.Doe@Gmail.Com"
  }' | jq '.'
echo -e "\n"

# Test 16: Zoho email
echo "Test 16: Zoho email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "business@zoho.com"
  }' | jq '.'
echo -e "\n"

# Test 17: Username with hyphens
echo "Test 17: Username with hyphens"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "mary-jane-watson@company.com"
  }' | jq '.'
echo -e "\n"

# Test 18: Simple admin email
echo "Test 18: Simple admin email"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "admin@startup.io"
  }' | jq '.'
echo -e "\n"

# Test 19: Me.com (iCloud alias)
echo "Test 19: Me.com (iCloud alias)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@me.com"
  }' | jq '.'
echo -e "\n"

# Test 20: Rocketmail (Yahoo alias)
echo "Test 20: Rocketmail (Yahoo alias)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@rocketmail.com"
  }' | jq '.'
echo -e "\n"

# Test 21: Error case - Invalid email format
echo "Test 21: Error case - Invalid email format (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "notanemail"
  }' | jq '.'
echo -e "\n"

# Test 22: Error case - Empty email
echo "Test 22: Error case - Empty email (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": ""
  }' | jq '.'
echo -e "\n"

# Test 23: Error case - Email with spaces
echo "Test 23: Error case - Email with spaces (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user @domain.com"
  }' | jq '.'
echo -e "\n"

# Test 24: GMX email (German provider)
echo "Test 24: GMX email (German provider)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@gmx.de"
  }' | jq '.'
echo -e "\n"

# Test 25: FastMail
echo "Test 25: FastMail"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@fastmail.com"
  }' | jq '.'
echo -e "\n"

# Test 26: Error case - Email with only @ symbol
echo "Test 26: Error case - Email with only @ symbol (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "@"
  }' | jq '.'
echo -e "\n"

# Test 27: Error case - Missing domain
echo "Test 27: Error case - Missing domain (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@"
  }' | jq '.'
echo -e "\n"

# Test 28: Error case - Missing username
echo "Test 28: Error case - Missing username (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "@domain.com"
  }' | jq '.'
echo -e "\n"

# Test 29: Error case - Multiple @ symbols
echo "Test 29: Error case - Multiple @ symbols (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@@domain.com"
  }' | jq '.'
echo -e "\n"

# Test 30: Edge case - Email with whitespace (should be trimmed)
echo "Test 30: Edge case - Email with whitespace (should be trimmed)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "  user@domain.com  "
  }' | jq '.'
echo -e "\n"

echo "========================================="
echo "All tests completed!"
echo "========================================="
