import type { TableColumn } from '@/services/types';

/**
 * Get value at a JSON path (e.g., "data.user.email" or "answers[0].text")
 */
export const getValueAtPath = (obj: any, path: string): any => {
  if (!path) return obj;

  // Handle array notation like "answers[0].text"
  // Split by '.' but preserve array indices
  const parts: string[] = [];
  let current = '';
  let bracketDepth = 0;

  for (let i = 0; i < path.length; i++) {
    const char = path[i];
    if (char === '[') {
      bracketDepth++;
      current += char;
    } else if (char === ']') {
      bracketDepth--;
      current += char;
    } else if (char === '.' && bracketDepth === 0) {
      if (current) {
        parts.push(current);
        current = '';
      }
    } else {
      current += char;
    }
  }
  if (current) {
    parts.push(current);
  }

  let result = obj;

  for (const part of parts) {
    // Handle array indices like "answers[0]" or just "[0]"
    const arrayMatch = part.match(/^(.+?)\[(\d+)\]$/);
    if (arrayMatch) {
      const [, key, index] = arrayMatch;
      if (result && typeof result === 'object') {
        if (key) {
          // Has key like "answers[0]"
          if (key in result) {
            result = result[key];
            if (Array.isArray(result)) {
              result = result[parseInt(index, 10)];
            } else {
              return undefined;
            }
          } else {
            return undefined;
          }
        } else {
          // Just "[0]" - result should be an array
          if (Array.isArray(result)) {
            result = result[parseInt(index, 10)];
          } else {
            return undefined;
          }
        }
      } else {
        return undefined;
      }
    } else {
      // Regular key access
      if (result && typeof result === 'object' && part in result) {
        result = result[part];
      } else {
        return undefined;
      }
    }
  }

  return result;
};

/**
 * Auto-detect dataType from JSON value
 */
export const detectValueType = (value: any): string => {
  if (value === null || value === undefined) {
    return 'text';
  }

  if (typeof value === 'string') {
    // Check if it's a date string (ISO format)
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}/.test(value)) {
      return 'date';
    }
    return 'text';
  }

  if (typeof value === 'number') {
    return 'number';
  }

  if (typeof value === 'boolean') {
    return 'boolean';
  }

  // Objects and arrays are stored as text (JSON string)
  if (typeof value === 'object') {
    return 'text';
  }

  return 'text';
};

/**
 * Sanitize a human name into a valid snake_case column name.
 */
export const sanitizeColumnName = (baseName: string): string =>
  baseName
    .replace(/[^a-zA-Z0-9_]/g, '_')
    .replace(/_+/g, '_')
    .replace(/^_|_$/g, '')
    .toLowerCase() || 'new_column';

/**
 * Generate a unique column name that doesn't collide with existing columns.
 */
export const generateColumnName = (baseName: string, existingColumns: TableColumn[]): string => {
  const sanitized = sanitizeColumnName(baseName);

  const existingNames = existingColumns
    .map(col => col.columnName || col.name)
    .filter(name => name && name.startsWith(sanitized));

  if (existingNames.length === 0) {
    return sanitized;
  }

  // Extract numbers from existing names
  const numbers = existingNames
    .map(name => {
      const match = name.match(new RegExp(`^${sanitized}(_\\d+)?$`));
      if (!match) return -1;
      if (!match[1]) return 0;
      return parseInt(match[1].substring(1), 10);
    })
    .filter(num => num >= 0)
    .sort((a, b) => a - b);

  if (numbers.length === 0 || numbers[0] !== 0) {
    return sanitized;
  }

  // Find the next available number
  for (let i = 0; i < numbers.length; i++) {
    if (numbers[i] !== i) {
      return i === 0 ? sanitized : `${sanitized}_${i}`;
    }
  }

  return `${sanitized}_${numbers.length}`;
};

/**
 * Calculate next column order given the current columns.
 */
export const calculateColumnOrder = (columns: TableColumn[]): number => {
  if (columns.length === 0) {
    return 1;
  }

  const orders = columns
    .map(col => col.columnOrder)
    .filter((order): order is number => typeof order === 'number')
    .sort((a, b) => b - a);

  const latestOrder = orders.length > 0 ? orders[0] : 0;
  return latestOrder + 1;
};
