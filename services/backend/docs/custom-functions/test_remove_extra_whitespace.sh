#!/bin/bash

# Test script for Remove Extra Whitespace API
# Endpoint: POST /api/v1/custom-functions/remove-extra-whitespace

BASE_URL="http://localhost:8080/api/v1/custom-functions/remove-extra-whitespace"

echo "=========================================="
echo "Remove Extra Whitespace API Tests"
echo "=========================================="
echo ""

# Test 1: Multiple spaces
echo "Test 1: Multiple consecutive spaces"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello    world    from    API"
  }' | jq '.'
echo -e "\n---\n"

# Test 2: Tabs
echo "Test 2: Tabs in text"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\tworld\tfrom\tAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 3: Newlines
echo "Test 3: Newlines in text"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\nworld\nfrom\nAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 4: Mixed whitespace
echo "Test 4: Mixed tabs, newlines, and spaces"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello  \t\n  world  \t  from  \n\t  API"
  }' | jq '.'
echo -e "\n---\n"

# Test 5: Leading whitespace
echo "Test 5: Leading whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "    \t\n   Hello world"
  }' | jq '.'
echo -e "\n---\n"

# Test 6: Trailing whitespace
echo "Test 6: Trailing whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello world    \t\n   "
  }' | jq '.'
echo -e "\n---\n"

# Test 7: Leading and trailing whitespace
echo "Test 7: Leading and trailing whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "   \t  Hello world  \n\t  "
  }' | jq '.'
echo -e "\n---\n"

# Test 8: Carriage returns
echo "Test 8: Carriage returns"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\rworld\rfrom\rAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 9: Windows line endings (CRLF)
echo "Test 9: Windows line endings (CRLF)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\r\nworld\r\nfrom\r\nAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 10: Non-breaking spaces
echo "Test 10: Non-breaking spaces (U+00A0)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello world from API"
  }' | jq '.'
echo -e "\n---\n"

# Test 11: Empty string
echo "Test 11: Empty string"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": ""
  }' | jq '.'
echo -e "\n---\n"

# Test 12: Only whitespace
echo "Test 12: Only whitespace (spaces, tabs, newlines)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "   \t\n\r   "
  }' | jq '.'
echo -e "\n---\n"

# Test 13: Single space (no changes)
echo "Test 13: Single space between words (no changes)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello world from API"
  }' | jq '.'
echo -e "\n---\n"

# Test 14: No whitespace
echo "Test 14: No whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "HelloWorldFromAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 15: Form feed
echo "Test 15: Form feed character"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\fworld\ffrom\fAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 16: Vertical tab
echo "Test 16: Vertical tab character"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello\vworld\vfrom\vAPI"
  }' | jq '.'
echo -e "\n---\n"

# Test 17: Multiple lines of text
echo "Test 17: Multiple lines of text"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Line one\n\n\nLine two\n\n\nLine three"
  }' | jq '.'
echo -e "\n---\n"

# Test 18: Paragraph with indentation
echo "Test 18: Paragraph with indentation"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "    This is a paragraph\n    with indentation\n    on each line"
  }' | jq '.'
echo -e "\n---\n"

# Test 19: Mixed content with special characters
echo "Test 19: Mixed content with special characters"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello,  \t world!  \n How  are   you?"
  }' | jq '.'
echo -e "\n---\n"

# Test 20: Unicode text with whitespace
echo "Test 20: Unicode text with whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Café   \t\n  Solutions    Inc"
  }' | jq '.'
echo -e "\n---\n"

# Test 21: Long text with multiple whitespace types
echo "Test 21: Long text with multiple whitespace types"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "This    is\ta\ntest\r\nwith     many\t\t\tdifferent   \n\n  types   of    whitespace"
  }' | jq '.'
echo -e "\n---\n"

# Test 22: Email with whitespace
echo "Test 22: Email with surrounding whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "   user@example.com   "
  }' | jq '.'
echo -e "\n---\n"

# Test 23: URL with whitespace
echo "Test 23: URL with surrounding whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "   https://example.com   "
  }' | jq '.'
echo -e "\n---\n"

# Test 24: JSON-like structure with whitespace
echo "Test 24: JSON-like structure with whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "{  \"name\"  :   \"John\"  ,  \"age\"  :  30  }"
  }' | jq '.'
echo -e "\n---\n"

# Test 25: Code snippet with whitespace
echo "Test 25: Code snippet with whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "function   test()  {  \n   return   true;  \n}"
  }' | jq '.'
echo -e "\n---\n"

# Test 26: CSV-like data with whitespace
echo "Test 26: CSV-like data with whitespace"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Name,  Email,   Phone\nJohn,  john@example.com,  555-1234"
  }' | jq '.'
echo -e "\n---\n"

# Test 27: Zero-width space (U+200B)
echo "Test 27: Zero-width space"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello​world​from​API"
  }' | jq '.'
echo -e "\n---\n"

# Test 28: Ideographic space (U+3000)
echo "Test 28: Ideographic space (CJK)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello　world　from　API"
  }' | jq '.'
echo -e "\n---\n"

# Test 29: En space (U+2002)
echo "Test 29: En space"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello world from API"
  }' | jq '.'
echo -e "\n---\n"

# Test 30: Em space (U+2003)
echo "Test 30: Em space"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input_text": "Hello world from API"
  }' | jq '.'
echo -e "\n---\n"

echo "=========================================="
echo "All tests completed!"
echo "=========================================="
