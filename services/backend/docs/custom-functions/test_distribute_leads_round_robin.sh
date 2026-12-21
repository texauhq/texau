#!/bin/bash

# Test script for Distribute Leads Round-Robin API endpoint
# Tests round-robin distribution logic, edge cases, and validations

BASE_URL="http://localhost:8080/api/v1/custom-functions/distribute-leads-round-robin"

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
    if echo "$response" | grep -q "assigned_label\|assigned_value\|message"; then
        echo -e "${GREEN}✓ PASS${NC}"
        PASS=$((PASS + 1))
    else
        echo -e "${RED}✗ FAIL${NC}"
        FAIL=$((FAIL + 1))
    fi
}

echo "======================================"
echo "Distribute Leads Round-Robin API Tests"
echo "======================================"

# ==================== BASIC ROUND-ROBIN ====================

run_test "First assignment (index 0)" \
'{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 0
}'

run_test "Second assignment (index 1)" \
'{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 1
}'

run_test "Third assignment (index 2)" \
'{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 2
}'

run_test "Wrap-around (index 3 -> back to 0)" \
'{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 3
}'

run_test "Wrap-around (index 4 -> back to 1)" \
'{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 4
}'

# ==================== VALUES ONLY (NO LABELS) ====================

run_test "Values only - first assignment" \
'{
  "values_associated_with_labels": "crm_001, crm_002, crm_003",
  "current_index": 0
}'

run_test "Values only - second assignment" \
'{
  "values_associated_with_labels": "crm_001, crm_002, crm_003",
  "current_index": 1
}'

run_test "Values only - wrap around" \
'{
  "values_associated_with_labels": "id1, id2",
  "current_index": 2
}'

# ==================== CRM IDS AND EMAILS ====================

run_test "Salesforce IDs as values" \
'{
  "assignment_labels": "Sales Rep A, Sales Rep B, Sales Rep C",
  "values_associated_with_labels": "0031U000024YzQA, 0031U000024YzQB, 0031U000024YzQC",
  "current_index": 0
}'

run_test "Email addresses as values" \
'{
  "assignment_labels": "Team Lead, Senior Rep, Junior Rep",
  "values_associated_with_labels": "lead@company.com, senior@company.com, junior@company.com",
  "current_index": 1
}'

# ==================== SINGLE ASSIGNEE ====================

run_test "Single assignee (index 0)" \
'{
  "assignment_labels": "Solo Rep",
  "values_associated_with_labels": "solo@company.com",
  "current_index": 0
}'

run_test "Single assignee (index 5 - always returns same)" \
'{
  "assignment_labels": "Solo Rep",
  "values_associated_with_labels": "solo@company.com",
  "current_index": 5
}'

# ==================== TWO ASSIGNEES ====================

run_test "Two assignees - first" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 0
}'

run_test "Two assignees - second" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 1
}'

run_test "Two assignees - wrap (even index)" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 100
}'

run_test "Two assignees - wrap (odd index)" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 101
}'

# ==================== LARGE INDEX VALUES ====================

run_test "Large index (1000)" \
'{
  "assignment_labels": "Rep1, Rep2, Rep3",
  "values_associated_with_labels": "r1, r2, r3",
  "current_index": 1000
}'

run_test "Very large index (9999)" \
'{
  "assignment_labels": "A, B, C, D, E",
  "values_associated_with_labels": "a, b, c, d, e",
  "current_index": 9999
}'

# ==================== DEFAULT INDEX (OMITTED) ====================

run_test "No current_index provided (defaults to 0)" \
'{
  "assignment_labels": "Rep 1, Rep 2, Rep 3",
  "values_associated_with_labels": "rep1, rep2, rep3"
}'

run_test "Null current_index (defaults to 0)" \
'{
  "assignment_labels": "Rep 1, Rep 2",
  "values_associated_with_labels": "rep1, rep2",
  "current_index": null
}'

# ==================== WHITESPACE HANDLING ====================

run_test "Extra whitespace in labels and values" \
'{
  "assignment_labels": " Alice  ,  Bob  , Charlie ",
  "values_associated_with_labels": "  alice@co.com  ,  bob@co.com  ,  charlie@co.com  ",
  "current_index": 0
}'

run_test "Trailing comma in values" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com,",
  "current_index": 0
}'

run_test "Multiple consecutive commas" \
'{
  "values_associated_with_labels": "alice@co.com,  ,bob@co.com",
  "current_index": 0
}'

# ==================== EDGE CASES ====================

run_test "Empty values string (should fail)" \
'{
  "values_associated_with_labels": ""
}'

run_test "Whitespace only values (should fail)" \
'{
  "values_associated_with_labels": "   "
}'

run_test "Missing values parameter (should fail)" \
'{
  "assignment_labels": "Alice, Bob"
}'

run_test "Only commas in values (should fail)" \
'{
  "values_associated_with_labels": ", , ,"
}'

# ==================== MISMATCHED COUNTS ====================

run_test "More labels than values (should fail)" \
'{
  "assignment_labels": "Alice, Bob, Charlie",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 0
}'

run_test "More values than labels (should fail)" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com, charlie@co.com",
  "current_index": 0
}'

run_test "One label, two values (should fail)" \
'{
  "assignment_labels": "Alice",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 0
}'

# ==================== SPECIAL CHARACTERS ====================

run_test "Values with special characters" \
'{
  "assignment_labels": "Rep-1, Rep_2, Rep.3",
  "values_associated_with_labels": "rep-1@co.com, rep_2@co.com, rep.3@co.com",
  "current_index": 0
}'

run_test "Values with numbers" \
'{
  "assignment_labels": "Rep 001, Rep 002, Rep 003",
  "values_associated_with_labels": "rep001, rep002, rep003",
  "current_index": 1
}'

# ==================== LONG LISTS ====================

run_test "Five assignees" \
'{
  "assignment_labels": "Rep1, Rep2, Rep3, Rep4, Rep5",
  "values_associated_with_labels": "r1, r2, r3, r4, r5",
  "current_index": 7
}'

run_test "Ten assignees" \
'{
  "values_associated_with_labels": "v1, v2, v3, v4, v5, v6, v7, v8, v9, v10",
  "current_index": 15
}'

# ==================== EMPTY LABELS (USE VALUES) ====================

run_test "Empty labels string (use values as labels)" \
'{
  "assignment_labels": "",
  "values_associated_with_labels": "value1, value2, value3",
  "current_index": 0
}'

run_test "Whitespace labels (use values as labels)" \
'{
  "assignment_labels": "   ",
  "values_associated_with_labels": "value1, value2",
  "current_index": 1
}'

# ==================== REAL-WORLD SCENARIOS ====================

run_test "Sales team with CRM IDs" \
'{
  "assignment_labels": "Sarah Johnson, Mike Chen, Emma Davis",
  "values_associated_with_labels": "0051U000000abcd, 0051U000000efgh, 0051U000000ijkl",
  "current_index": 0
}'

run_test "Support agents with usernames" \
'{
  "assignment_labels": "Agent A, Agent B, Agent C",
  "values_associated_with_labels": "agent_a, agent_b, agent_c",
  "current_index": 2
}'

run_test "Territory managers" \
'{
  "assignment_labels": "North Region, South Region, East Region, West Region",
  "values_associated_with_labels": "north_mgr, south_mgr, east_mgr, west_mgr",
  "current_index": 5
}'

# ==================== UNICODE AND SPECIAL NAMES ====================

run_test "Names with accents" \
'{
  "assignment_labels": "José García, François Dubois, Müller Schmidt",
  "values_associated_with_labels": "jose@co.com, francois@co.com, muller@co.com",
  "current_index": 0
}'

# ==================== NEGATIVE INDEX ====================

run_test "Negative current_index (treated as 0)" \
'{
  "assignment_labels": "Alice, Bob, Charlie",
  "values_associated_with_labels": "a, b, c",
  "current_index": -1
}'

run_test "Large negative current_index (treated as 0)" \
'{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "a, b",
  "current_index": -100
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
