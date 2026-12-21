#!/bin/bash

# Test script for Normalize and Deduplicate List custom function
# Usage: bash test_normalize_deduplicate_list.sh

BASE_URL="http://localhost:8080/api/v1/custom-functions/normalize-deduplicate-list"

echo "========================================="
echo "Testing Normalize and Deduplicate List"
echo "========================================="
echo ""

# Test 1: Basic comma-separated list
echo "Test 1: Basic comma-separated list"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "apple, banana, apple, orange, banana"
  }' | jq '.'
echo -e "\n"

# Test 2: JSON array input
echo "Test 2: JSON array input"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[\"apple\", \"banana\", \"apple\", \"orange\"]"
  }' | jq '.'
echo -e "\n"

# Test 3: With whitespace and empty values (default removal)
echo "Test 3: With whitespace and empty values (default removal)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": " apple ,  , banana,  apple  , , orange  "
  }' | jq '.'
echo -e "\n"

# Test 4: Preserve empty values
echo "Test 4: Preserve empty values"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "apple, , banana, apple",
    "remove_empty_values": false
  }' | jq '.'
echo -e "\n"

# Test 5: Case sensitivity
echo "Test 5: Case sensitivity"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "Apple, apple, APPLE, banana"
  }' | jq '.'
echo -e "\n"

# Test 6: Mixed type JSON array
echo "Test 6: Mixed type JSON array"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[\"apple\", 123, true, \"apple\", 123]"
  }' | jq '.'
echo -e "\n"

# Test 7: Single item
echo "Test 7: Single item"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "apple"
  }' | jq '.'
echo -e "\n"

# Test 8: All duplicates
echo "Test 8: All duplicates"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "apple, apple, apple, apple"
  }' | jq '.'
echo -e "\n"

# Test 9: All empty values (with default removal)
echo "Test 9: All empty values (with default removal)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": " , , ,  "
  }' | jq '.'
echo -e "\n"

# Test 10: Special characters and Unicode
echo "Test 10: Special characters and Unicode"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "café, naïve, café, résumé, naïve"
  }' | jq '.'
echo -e "\n"

# Test 11: Numbers and strings
echo "Test 11: Numbers and strings"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "123, 456, 123, apple, 456"
  }' | jq '.'
echo -e "\n"

# Test 12: Long list with duplicates
echo "Test 12: Long list with duplicates"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "a, b, c, d, e, a, b, c, d, e, f, g, h"
  }' | jq '.'
echo -e "\n"

# Test 13: Email list deduplication
echo "Test 13: Email list deduplication"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "user@example.com, admin@test.com, user@example.com, test@demo.com"
  }' | jq '.'
echo -e "\n"

# Test 14: URL list deduplication
echo "Test 14: URL list deduplication"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "https://example.com, https://test.com, https://example.com, https://demo.com"
  }' | jq '.'
echo -e "\n"

# Test 15: Tags with spaces
echo "Test 15: Tags with spaces"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "web development, data science, web development, machine learning, data science"
  }' | jq '.'
echo -e "\n"

# Test 16: Only whitespace items
echo "Test 16: Only whitespace items"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "   ,    ,     "
  }' | jq '.'
echo -e "\n"

# Test 17: Preserve empty with all empty values
echo "Test 17: Preserve empty with all empty values"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": " , , , ",
    "remove_empty_values": false
  }' | jq '.'
echo -e "\n"

# Test 18: JSON array with empty strings
echo "Test 18: JSON array with empty strings"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[\"apple\", \"\", \"banana\", \"\", \"apple\"]"
  }' | jq '.'
echo -e "\n"

# Test 19: Error case - Whitespace only input (should return error)
echo "Test 19: Error case - Whitespace only input (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "     "
  }' | jq '.'
echo -e "\n"

# Test 20: Error case - Empty string input (should return error)
echo "Test 20: Error case - Empty string input (should return error)"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": ""
  }' | jq '.'
echo -e "\n"

# Test 21: Empty JSON array
echo "Test 21: Empty JSON array"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[]"
  }' | jq '.'
echo -e "\n"

# Test 22: JSON array with null values
echo "Test 22: JSON array with null values"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[null, \"apple\", null, \"banana\"]"
  }' | jq '.'
echo -e "\n"

# Test 23: JSON array with nested objects
echo "Test 23: JSON array with nested objects"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[{\"name\":\"test\"}, \"apple\", {\"name\":\"test\"}]"
  }' | jq '.'
echo -e "\n"

# Test 24: Malformed JSON (starts with [ but invalid)
echo "Test 24: Malformed JSON (starts with [ but invalid) - should fallback to comma-separated"
curl -X POST "$BASE_URL" \
  -H "Content-Type: application/json" \
  -d '{
    "input": "[apple, banana, orange"
  }' | jq '.'
echo -e "\n"

echo "========================================="
echo "All tests completed!"
echo "========================================="
