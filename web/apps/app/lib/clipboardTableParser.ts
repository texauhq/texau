/**
 * Parses tabular clipboard text (TSV from Google Sheets / Excel, or CSV) into a 2D string matrix.
 * Supports RFC-4180 style quoted cells with embedded newlines and escaped quotes (`""`).
 */

function parseDelimited(text: string, delimiter: string): string[][] {
  if (!text) return [];

  const normalized = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;
  let fieldStarted = false;

  for (let i = 0; i < normalized.length; i++) {
    const ch = normalized[i];

    if (inQuotes) {
      if (ch === '"') {
        if (normalized[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
      continue;
    }

    if (ch === '"' && !fieldStarted) {
      inQuotes = true;
      fieldStarted = true;
      continue;
    }

    if (ch === delimiter) {
      row.push(field);
      field = '';
      fieldStarted = false;
      continue;
    }

    if (ch === '\n') {
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
      fieldStarted = false;
      continue;
    }

    field += ch;
    fieldStarted = true;
  }

  if (fieldStarted || row.length > 0) {
    row.push(field);
    rows.push(row);
  }

  // Strip trailing empty newline rows emitted by Google Sheets / Excel copy
  while (
    rows.length > 0 &&
    rows[rows.length - 1].length === 1 &&
    rows[rows.length - 1][0] === ''
  ) {
    rows.pop();
  }

  return rows;
}

export function parseTabularClipboard(text: string): string[][] {
  if (!text) return [];

  if (text.includes('\t')) {
    return parseDelimited(text, '\t');
  }

  const csvRows = parseDelimited(text, ',');
  if (
    csvRows.length > 1 &&
    csvRows.filter((row) => row.length > 1).length >= 2
  ) {
    return csvRows;
  }

  return parseDelimited(text, '\t');
}
