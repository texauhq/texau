# Distribute Leads Round-Robin

## Overview
Distributes rows (leads, tasks, assignments) among team members using round-robin rotation. Ensures even distribution by cycling through a list of assignees sequentially, preventing any single person from being overloaded while others remain idle.

## Endpoint
```
POST /api/v1/custom-functions/distribute-leads-round-robin
```

## Request Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `assignment_labels` | string | No | Comma-separated list of labels (e.g., employee names: "Alice, Bob, Charlie") |
| `values_associated_with_labels` | string | Yes | Comma-separated list of values (e.g., CRM IDs, emails: "id123, id456, id789") |
| `current_index` | integer | No | Current rotation index (0-based). Defaults to 0. Used for stateful rotation across multiple calls. |

## Response

| Field | Type | Description |
|-------|------|-------------|
| `assigned_label` | string | The label assigned for this row (name if provided, otherwise the value) |
| `assigned_value` | string | The value assigned for this row (CRM ID, email, etc.) |
| `assignment_index` | integer | Index of the assignment in the list (0-based) |
| `next_index` | integer | Next index to use for the subsequent assignment (for stateful rotation) |
| `total_assignments` | integer | Total number of possible assignments |

## Functionality

### Round-Robin Logic
- **Sequential Distribution**: Assigns each row to the next person in the list
- **Modulo Wrap-Around**: After reaching the end of the list, wraps back to the beginning
- **Even Distribution**: Ensures all team members receive approximately equal assignments
- **Stateful Rotation**: Use `current_index` and `next_index` to maintain state across multiple rows

### Label and Value Pairing
- **Labels (Optional)**: Human-readable names (e.g., "Alice Smith", "Bob Jones")
- **Values (Required)**: System values corresponding to labels (e.g., CRM IDs, emails, usernames)
- **Count Matching**: If labels are provided, their count must exactly match values count
- **Ordering**: Labels and values must be in matching order (label[0] → value[0], label[1] → value[1], etc.)

### Index Handling
- **Default Start**: If no `current_index` provided, starts at 0 (first assignee)
- **Modulo Calculation**: `assignment_index = current_index % total_assignments`
- **Negative Handling**: Negative indices are treated as 0
- **Large Indices**: Any index works due to modulo operation

### Comma-Separated Parsing
- **Whitespace Trimming**: Leading/trailing spaces automatically removed
- **Empty Values**: Consecutive commas or trailing commas are handled gracefully
- **No Quotes**: Values don't need to be quoted

## Edge Cases and Validations

### Input Validation
- **Empty values**: Returns error "values_associated_with_labels cannot be empty or only whitespace"
- **Whitespace only values**: Trimmed and rejected as empty
- **No values after parsing**: Returns error "values_associated_with_labels must contain at least one value"
- **Mismatched counts**: Returns error "assignment_labels count (X) must equal values_associated_with_labels count (Y)"

### Label Handling
- **No labels provided**: Uses values as both label and value in response
- **Empty label string**: Treated as no labels provided
- **Whitespace-only labels**: Treated as no labels provided

### Index Handling
- **Null current_index**: Defaults to 0
- **Negative current_index**: Treated as 0
- **Index > list length**: Handled via modulo (e.g., index 5 with 3 values → assigns to index 2)
- **Very large index**: Works correctly due to modulo operation

### Parsing Edge Cases
- **Trailing commas**: "Alice, Bob," → ["Alice", "Bob"]
- **Multiple consecutive commas**: "Alice,  ,Bob" → ["Alice", "Bob"]
- **Extra whitespace**: " Alice , Bob " → ["Alice", "Bob"]
- **Single value**: "Alice" → ["Alice"]

## Examples

### Example 1: First assignment (with labels and values)
**Request:**
```json
{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 0
}
```

**Response:**
```json
{
  "assigned_label": "Alice Smith",
  "assigned_value": "alice@company.com",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 3
}
```

### Example 2: Second assignment (continuing rotation)
**Request:**
```json
{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 1
}
```

**Response:**
```json
{
  "assigned_label": "Bob Jones",
  "assigned_value": "bob@company.com",
  "assignment_index": 1,
  "next_index": 2,
  "total_assignments": 3
}
```

### Example 3: Wrap-around (back to beginning)
**Request:**
```json
{
  "assignment_labels": "Alice Smith, Bob Jones, Charlie Brown",
  "values_associated_with_labels": "alice@company.com, bob@company.com, charlie@company.com",
  "current_index": 3
}
```

**Response:**
```json
{
  "assigned_label": "Alice Smith",
  "assigned_value": "alice@company.com",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 3
}
```

### Example 4: Values only (no labels)
**Request:**
```json
{
  "values_associated_with_labels": "crm_001, crm_002, crm_003",
  "current_index": 0
}
```

**Response:**
```json
{
  "assigned_label": "crm_001",
  "assigned_value": "crm_001",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 3
}
```

### Example 5: CRM IDs as values
**Request:**
```json
{
  "assignment_labels": "Sales Rep A, Sales Rep B",
  "values_associated_with_labels": "0031U000024YzQA, 0031U000024YzQB",
  "current_index": 0
}
```

**Response:**
```json
{
  "assigned_label": "Sales Rep A",
  "assigned_value": "0031U000024YzQA",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 2
}
```

### Example 6: Single assignee (always assigns to same person)
**Request:**
```json
{
  "assignment_labels": "Solo Rep",
  "values_associated_with_labels": "solo@company.com",
  "current_index": 5
}
```

**Response:**
```json
{
  "assigned_label": "Solo Rep",
  "assigned_value": "solo@company.com",
  "assignment_index": 0,
  "next_index": 0,
  "total_assignments": 1
}
```

### Example 7: Large current_index (modulo wraps around)
**Request:**
```json
{
  "assignment_labels": "Alice, Bob",
  "values_associated_with_labels": "alice@co.com, bob@co.com",
  "current_index": 100
}
```

**Response:**
```json
{
  "assigned_label": "Alice",
  "assigned_value": "alice@co.com",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 2
}
```
**Note**: 100 % 2 = 0, so assigns to Alice

### Example 8: Whitespace handling
**Request:**
```json
{
  "assignment_labels": " Alice  ,  Bob  , Charlie ",
  "values_associated_with_labels": "  alice@co.com  ,  bob@co.com  ,  charlie@co.com  "
}
```

**Response:**
```json
{
  "assigned_label": "Alice",
  "assigned_value": "alice@co.com",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 3
}
```

### Example 9: Email addresses as values
**Request:**
```json
{
  "assignment_labels": "Team Lead, Senior Rep, Junior Rep",
  "values_associated_with_labels": "lead@company.com, senior@company.com, junior@company.com",
  "current_index": 1
}
```

**Response:**
```json
{
  "assigned_label": "Senior Rep",
  "assigned_value": "senior@company.com",
  "assignment_index": 1,
  "next_index": 2,
  "total_assignments": 3
}
```

### Example 10: Default index (omitted current_index)
**Request:**
```json
{
  "assignment_labels": "Rep 1, Rep 2, Rep 3",
  "values_associated_with_labels": "rep1, rep2, rep3"
}
```

**Response:**
```json
{
  "assigned_label": "Rep 1",
  "assigned_value": "rep1",
  "assignment_index": 0,
  "next_index": 1,
  "total_assignments": 3
}
```

## Use Cases

1. **Lead Distribution**: Evenly distribute incoming leads among sales representatives
2. **Support Ticket Assignment**: Rotate support tickets among customer service agents
3. **Task Assignment**: Distribute tasks among team members for balanced workload
4. **Reviewer Assignment**: Assign pull requests or documents to reviewers in rotation
5. **Territory Management**: Rotate prospects among regional managers
6. **Shift Scheduling**: Assign on-call shifts in fair rotation
7. **Email Assignment**: Route support emails to team members round-robin
8. **CRM Lead Routing**: Automatically assign CRM records to sales team
9. **Queue Management**: Distribute queue items evenly among workers
10. **Workload Balancing**: Prevent any single person from being overwhelmed

## Workflow Integration

### Stateless Usage (Single Row)
For distributing a single row without maintaining state:
```json
{
  "assignment_labels": "Alice, Bob, Charlie",
  "values_associated_with_labels": "alice@co.com, bob@co.com, charlie@co.com"
}
```
Always assigns to first person (Alice).

### Stateful Usage (Multiple Rows)
For distributing multiple rows, use `next_index` from previous response:

**Row 1:**
```json
Request: { "current_index": 0, ... }
Response: { "next_index": 1, ... }
```

**Row 2:**
```json
Request: { "current_index": 1, ... }  // Use previous next_index
Response: { "next_index": 2, ... }
```

**Row 3:**
```json
Request: { "current_index": 2, ... }
Response: { "next_index": 0, ... }  // Wrapped back to start
```

### External State Management
If maintaining state externally (database, cache):
1. Store current rotation index
2. Retrieve index before each assignment
3. Use `next_index` from response to update stored index
4. Pass stored index as `current_index` for next assignment

## Error Responses

### 400 Bad Request - Empty Values
```json
{
  "message": "Key: 'DistributeLeadsRoundRobinRequest.ValuesAssociatedWithLabels' Error:Field validation for 'ValuesAssociatedWithLabels' failed on the 'required' tag"
}
```

### 400 Bad Request - Whitespace Only Values
```json
{
  "message": "values_associated_with_labels cannot be empty or only whitespace"
}
```

### 400 Bad Request - No Values After Parsing
```json
{
  "message": "values_associated_with_labels must contain at least one value"
}
```

### 400 Bad Request - Mismatched Counts
```json
{
  "message": "assignment_labels count (3) must equal values_associated_with_labels count (2)"
}
```

## Best Practices

1. **Use Labels for Readability**: Provide descriptive names for better tracking
2. **Maintain State**: For multiple rows, use `next_index` to continue rotation
3. **Validate Counts**: Ensure labels and values arrays have matching lengths
4. **Store Assignments**: Log assignments for audit trail
5. **Handle Updates**: If team changes, update both labels and values together
6. **Use IDs for Values**: Use stable identifiers (CRM IDs, emails) not display names
7. **Start Fresh**: Reset `current_index` to 0 when starting new batch
8. **Monitor Distribution**: Track actual assignment counts to verify even distribution
9. **Handle Absences**: Remove team members from lists when unavailable
10. **Document Mapping**: Keep documentation of label → value mappings

## Performance Considerations

- **O(1) Assignment**: Each assignment is constant time (modulo operation)
- **O(n) Parsing**: Parsing comma-separated lists is linear in string length
- **No Database**: Stateless function (caller manages state)
- **Memory**: Minimal memory usage (stores parsed lists temporarily)
- **Concurrent Safe**: Each request is independent (if state managed externally)

## Technical Details

### Implementation
- **Language**: Go (Golang)
- **Algorithm**: Modulo-based round-robin (index % count)
- **Parsing**: Custom comma-separated parser with whitespace trimming
- **Validation**: Count matching, empty value checking

### Modulo Math
```
assignment_index = current_index % total_assignments
next_index = (current_index + 1) % total_assignments
```

Examples:
- Index 0, Total 3 → Assigns to 0, Next 1
- Index 2, Total 3 → Assigns to 2, Next 0 (wrap)
- Index 5, Total 3 → Assigns to 2 (5 % 3), Next 0

### State Management
This function is **stateless**. The caller is responsible for:
- Storing current rotation index
- Retrieving index before each call
- Updating index with `next_index` after each call
- Resetting index when appropriate

## Related Functions

- **Count Occurrences**: Count assignments to each team member
- **Normalize Deduplicate List**: Clean assignment lists before use
- **Identify Email Type**: Validate email addresses in values

## Limitations

1. **No Built-in State**: Caller must manage rotation state externally
2. **Equal Weighting**: All assignees get equal share (no priority/weight support)
3. **No Capacity Limits**: Doesn't check if assignee is at capacity
4. **No Availability**: Doesn't check if assignee is available
5. **No Reassignment**: Doesn't handle reassignments or rejections
6. **Simple Parsing**: Commas in values not supported (use different delimiter)
7. **No Validation**: Doesn't validate that values are valid IDs/emails
8. **No Deduplication**: Duplicate values allowed (caller should deduplicate)

## Changelog

### Version 1.0.0 (BETA)
- Initial implementation
- Round-robin rotation with modulo
- Support for labels and values
- Stateful rotation via current_index/next_index
- Comma-separated list parsing
- Count validation
- Whitespace handling
