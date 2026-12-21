interface FormulaReferenceEntry {
  name: string;
  syntax: string;
  description: string;
  example: string;
  result?: string;
  alias?: string;
  setup?: string;
}

// Keep these examples aligned with the function registry in pkg/formula/validator/functions.go.
export const formulaReference: Record<string, FormulaReferenceEntry[]> = {
  Logic: [
    { name: 'IF', syntax: 'condition, value_if_true[, value_if_false]', description: 'Choose a value based on a condition. If the false value is omitted and the condition is false, returns null.', example: 'IF(150 >= 100, "Qualified", "Review")', result: '"Qualified"' },
    { name: 'AND', syntax: 'condition, …', description: 'Return true when every condition is true.', example: 'AND(150 >= 100, 82 >= 80)', result: 'true' },
    { name: 'OR', syntax: 'condition, …', description: 'Return true when at least one condition is true.', example: 'OR(150 >= 100, 82 >= 90)', result: 'true' },
    { name: 'NOT', syntax: 'condition', description: 'Reverse a true or false value.', example: 'NOT(82 >= 90)', result: 'true' },
    { name: 'COALESCE', syntax: 'value, …', description: 'Return the first value that is present. Skips null, empty text, and the text "null".', example: 'COALESCE(null, "", "Unknown")', result: '"Unknown"' },
  ],
  Text: [
    { name: 'CONCAT', alias: 'CONCATENATE', syntax: 'value, …', description: 'Join values into one string.', example: 'CONCAT("Maya", " ", "Chen")', result: '"Maya Chen"' },
    { name: 'CONTAINS', alias: 'INCLUDES', syntax: 'text, substring', description: 'Check whether text contains the specified substring.', example: 'CONTAINS("maya@example.com", "@example.com")', result: 'true' },
    { name: 'LEN', alias: 'LENGTH', syntax: 'text', description: 'Count the characters in text.', example: 'LEN("Maya")', result: '4' },
    { name: 'UPPER', syntax: 'text', description: 'Convert text to uppercase.', example: 'UPPER("Maya")', result: '"MAYA"' },
    { name: 'LOWER', syntax: 'text', description: 'Convert text to lowercase.', example: 'LOWER("Maya")', result: '"maya"' },
    { name: 'TRIM', syntax: 'text', description: 'Remove leading and trailing whitespace.', example: 'TRIM("  Maya  ")', result: '"Maya"' },
    { name: 'REPLACE', syntax: 'text, old_text, new_text', description: 'Replace every occurrence of old text.', example: 'REPLACE("north-star", "-", " ")', result: '"north star"' },
    { name: 'SPLIT', syntax: 'text, delimiter, index', description: 'Split text and return one part. The first part is at index 0.', example: 'SPLIT("maya@example.com", "@", 0)', result: '"maya"' },
    { name: 'SUBSTRING', syntax: 'text, start, length', description: 'Extract characters from a zero-based start index. The third argument is the number of characters to return.', example: 'SUBSTRING("abcdef", 2, 3)', result: '"cde"' },
    { name: 'AFTER', syntax: 'text, delimiter', description: 'Return the text after the first delimiter. A missing delimiter returns empty text.', example: 'AFTER("maya@example.com", "@")', result: '"example.com"' },
  ],
  Math: [
    { name: 'ABS', syntax: 'number', description: 'Return the absolute value.', example: 'ABS(-12)', result: '12' },
    { name: 'MIN', syntax: 'number, …', description: 'Return the smallest number.', example: 'MIN(82, 75)', result: '75' },
    { name: 'MAX', syntax: 'number, …', description: 'Return the largest number.', example: 'MAX(82, 90)', result: '90' },
    { name: 'ROUND', syntax: 'number[, decimals]', description: 'Round to the given decimal places. Defaults to zero decimal places.', example: 'ROUND(12.345, 2)', result: '12.35' },
    { name: 'FLOOR', syntax: 'number', description: 'Round down to the nearest integer.', example: 'FLOOR(8.9)', result: '8' },
    { name: 'CEIL', syntax: 'number', description: 'Round up to the nearest integer.', example: 'CEIL(8.1)', result: '9' },
  ],
  'URLs and email': [
    { name: 'DOMAIN', alias: 'EXTRACT_DOMAIN', syntax: 'text', description: 'Extract the lowercase domain from a URL or email address.', example: 'DOMAIN("maya@example.com")', result: '"example.com"' },
    { name: 'CLEAN_URL', syntax: 'url', description: 'Normalize a URL and remove tracking parameters such as utm_source, fbclid, and gclid.', example: 'CLEAN_URL("https://example.com/about?utm_source=campaign")', result: '"https://example.com/about"' },
    { name: 'EXTRACT_EMAIL', syntax: 'text', description: 'Extract the first email address from text.', example: 'EXTRACT_EMAIL("Email Maya at maya@example.com")', result: '"maya@example.com"' },
    { name: 'IS_VALID_EMAIL', syntax: 'text', description: 'Check whether text has the format of an email address.', example: 'IS_VALID_EMAIL("maya@example.com")', result: 'true' },
  ],
  'Names and extraction': [
    { name: 'FIRST_NAME', syntax: 'full_name', description: 'Return the first word of a full name.', example: 'FIRST_NAME("Maya Chen")', result: '"Maya"' },
    { name: 'LAST_NAME', syntax: 'full_name', description: 'Return the last word of a full name with at least two words.', example: 'LAST_NAME("Maya Chen")', result: '"Chen"' },
    { name: 'TITLE_CASE', syntax: 'text', description: 'Convert words to title case.', example: 'TITLE_CASE("maya chen")', result: '"Maya Chen"' },
    { name: 'SLUGIFY', syntax: 'text', description: 'Convert text to a lowercase URL slug.', example: 'SLUGIFY("Northstar Labs")', result: '"northstar-labs"' },
    { name: 'REGEX_EXTRACT', syntax: 'text, pattern', description: 'Return the first regex match, or the first capture group when the pattern has one.', example: 'REGEX_EXTRACT("Lead #482", "#([0-9]+)")', result: '"482"' },
    { name: 'JSON_GET', syntax: 'json, path', description: 'Read a dot-separated path from a JSON object or JSON string.', example: 'JSON_GET("{\\"company\\":{\\"industry\\":\\"Software\\"}}", "company.industry")', result: '"Software"' },
  ],
  'Lookups and rows': [
    {
      name: 'LOOKUP',
      syntax: 'table_id, match_column_id, value, return_column_id',
      description: 'Return a column value from the earliest matching row in another table.',
      example: 'LOOKUP("table_id", "domain_column_id", DOMAIN({{Email}}), "industry_column_id")',
      setup: 'Use the target table and column IDs, and insert your email column.',
    },
    {
      name: 'LOOKUP_COUNT',
      syntax: 'table_id, match_column_id, value',
      description: 'Count rows in another table that match the given value.',
      example: 'LOOKUP_COUNT("table_id", "domain_column_id", DOMAIN({{Email}}))',
      setup: 'Use the target table and column IDs, and insert your email column.',
    },
    {
      name: 'LOOKUP_ROW_ID',
      syntax: 'table_id, match_column_id, value',
      description: 'Return the ID of the earliest matching row in another table.',
      example: 'LOOKUP_ROW_ID("table_id", "domain_column_id", DOMAIN({{Email}}))',
      setup: 'Use the target table and column IDs, and insert your email column.',
    },
    { name: 'ROW_ID', syntax: '', description: 'Return the current row ID.', example: 'ROW_ID()' },
    {
      name: 'RANK_BY_GROUP',
      syntax: 'group_column, sort_column[, order]',
      description: 'Rank a row within its group, starting at 1. Order can be "asc" (default) or "desc".',
      example: 'RANK_BY_GROUP({{Company}}, {{Score}}, "desc")',
      setup: 'Insert your group and sort columns.',
    },
    { name: 'IS_SUPPRESSED', syntax: 'value[, kind]', description: 'Check the workspace suppression list. The default kind is email.', example: 'IS_SUPPRESSED("maya@example.com")' },
  ],
  'Cell metadata': [
    { name: 'STATUS', syntax: 'column', description: 'Return the processing status of a referenced cell.', example: 'STATUS({{Enrichment}})', setup: 'Insert the column whose status you want to read.' },
    { name: 'ERROR', syntax: 'column', description: 'Return the error message of a referenced cell.', example: 'ERROR({{Enrichment}})', setup: 'Insert the column whose error you want to read.' },
    { name: 'PROVIDER', syntax: 'column', description: 'Return the winning waterfall provider of a referenced cell.', example: 'PROVIDER({{Enrichment}})', setup: 'Insert the column whose provider you want to read.' },
  ],
};

export const formulaReferenceEntries = Object.entries(formulaReference).flatMap(([category, entries]) =>
  entries.flatMap((entry) => {
    const canonical = { ...entry, category };
    return entry.alias
      ? [canonical, { ...canonical, name: entry.alias, alias: entry.name, example: entry.alias + entry.example.slice(entry.name.length) }]
      : [canonical];
  })
);
