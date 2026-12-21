#!/bin/bash

# Test the Count Occurrences endpoint
# This script can be used to manually test the implementation once the server is running

BASE_URL="http://localhost:8080/api/v1/custom-functions"

echo "Testing Count Occurrences Function"
echo "==================================="

# Test 1: Basic comma-separated list
echo -e "\nTest 1: Basic comma-separated list"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple,banana,apple,orange,banana,apple"}' \
  | jq .

# Test 2: Case-insensitive (default)
echo -e "\nTest 2: Case-insensitive counting (default)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "Apple,BANANA,apple,Orange,banana,APPLE"}' \
  | jq .

# Test 3: Case-sensitive
echo -e "\nTest 3: Case-sensitive counting"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "Apple,BANANA,apple,Orange,banana,APPLE", "case_insensitive": false}' \
  | jq .

# Test 4: Space separator
echo -e "\nTest 4: Space separator"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "the quick brown fox jumps over the lazy dog", "separator": " "}' \
  | jq .

# Test 5: Custom separator (pipe)
echo -e "\nTest 5: Custom separator (pipe)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple|banana|apple|orange", "separator": "|"}' \
  | jq .

# Test 6: Limit results (top 2)
echo -e "\nTest 6: Limit results (top 2)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple,banana,cherry,apple,date,banana,apple,cherry", "limit": 2}' \
  | jq .

# Test 7: Survey responses
echo -e "\nTest 7: Survey responses"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "Yes,No,Yes,Maybe,Yes,No,Yes,Maybe,Yes"}' \
  | jq .

# Test 8: Empty items (should be filtered)
echo -e "\nTest 8: Empty items (should be filtered)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple,,banana,,orange"}' \
  | jq .

# Test 9: Whitespace around items (should be trimmed)
echo -e "\nTest 9: Whitespace around items (should be trimmed)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": " apple , banana , apple "}' \
  | jq .

# Test 10: Single item
echo -e "\nTest 10: Single item"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple"}' \
  | jq .

# Test 11: Multi-character separator
echo -e "\nTest 11: Multi-character separator"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple :: banana :: apple :: orange", "separator": " :: "}' \
  | jq .

# Test 12: Unicode characters
echo -e "\nTest 12: Unicode characters"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "café,résumé,café,naïve,café", "case_insensitive": false}' \
  | jq .

# Test 13: Numbers
echo -e "\nTest 13: Numbers"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "100,200,100,300,200,100"}' \
  | jq .

# Test 14: Empty string (should fail)
echo -e "\nTest 14: Empty string (should fail with 400)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": ""}' \
  | jq .

# Test 15: Whitespace only (should fail)
echo -e "\nTest 15: Whitespace only (should fail with 400)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "   "}' \
  | jq .

# Test 16: Limit is 0 (no limit)
echo -e "\nTest 16: Limit is 0 (no limit)"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple,banana,cherry,date,elderberry", "limit": 0}' \
  | jq .

# Test 17: All duplicates
echo -e "\nTest 17: All duplicates"
curl -X POST "$BASE_URL/count-occurrences" \
  -H "Content-Type: application/json" \
  -d '{"input": "apple,apple,apple,apple"}' \
  | jq .

echo -e "\n\nAll tests completed!"
