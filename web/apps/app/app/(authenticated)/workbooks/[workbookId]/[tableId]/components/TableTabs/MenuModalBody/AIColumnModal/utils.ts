/**
 * Utility functions for AI Column Test Flow
 */

import type { ContentType } from './types';

/**
 * Detects if content is valid JSON or plain text
 */
export const detectContentType = (content: string): ContentType => {
  if (!content || typeof content !== 'string') {
    return 'text';
  }

  try {
    const parsed = JSON.parse(content);
    // Ensure it's an object or array, not just a primitive
    if (typeof parsed === 'object' && parsed !== null) {
      return 'json';
    }
    return 'text';
  } catch {
    return 'text';
  }
};

/**
 * Safely parses JSON content
 */
export const parseJsonContent = (content: string): object | null => {
  try {
    return JSON.parse(content);
  } catch {
    return null;
  }
};

/**
 * Formats JSON for display with proper indentation
 */
export const formatJson = (obj: any): string => {
  if (obj === null || obj === undefined) {
    return '';
  }
  
  if (typeof obj === 'string') {
    return obj;
  }
  
  try {
    return JSON.stringify(obj, null, 2);
  } catch {
    return String(obj);
  }
};

/**
 * Truncates text to specified length with ellipsis
 */
export const truncateText = (text: string, maxLength: number = 200): string => {
  if (!text || text.length <= maxLength) {
    return text;
  }
  return text.substring(0, maxLength) + '...';
};

/**
 * Extracts all keys from a JSON object (including nested keys with dot notation)
 */
export const extractJsonKeys = (obj: any, prefix: string = ''): string[] => {
  if (!obj || typeof obj !== 'object') {
    return [];
  }

  const keys: string[] = [];

  for (const key in obj) {
    if (Object.prototype.hasOwnProperty.call(obj, key)) {
      const fullKey = prefix ? `${prefix}.${key}` : key;
      keys.push(fullKey);

      // Recursively get nested keys
      const value = obj[key];
      if (value && typeof value === 'object' && !Array.isArray(value)) {
        keys.push(...extractJsonKeys(value, fullKey));
      }
    }
  }

  return keys;
};

/**
 * Converts camelCase or snake_case to Title Case
 */
export const toTitleCase = (str: string): string => {
  if (!str) return '';

  // Replace underscores with spaces
  let result = str.replace(/_/g, ' ');

  // Add space before capital letters in camelCase
  result = result.replace(/([A-Z])/g, ' $1');

  // Capitalize first letter of each word
  result = result
    .split(' ')
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
    .join(' ');

  return result.trim();
};

/**
 * Gets a value from nested object using dot notation path
 */
export const getNestedValue = (obj: any, path: string): any => {
  if (!obj || !path) return undefined;

  const keys = path.split('.');
  let current = obj;

  for (const key of keys) {
    if (current === null || current === undefined) {
      return undefined;
    }
    current = current[key];
  }

  return current;
};

/**
 * Validates if a column name is valid (not empty and doesn't contain special chars)
 */
export const isValidColumnName = (name: string): boolean => {
  if (!name || name.trim() === '') {
    return false;
  }

  // Allow letters, numbers, spaces, underscores, and hyphens
  const validPattern = /^[a-zA-Z0-9\s_-]+$/;
  return validPattern.test(name);
};

/**
 * Checks if column names in an array are unique
 */
export const hasUniqueColumnNames = (names: string[]): boolean => {
  const seen = new Set<string>();

  for (const name of names) {
    const normalized = name.trim().toLowerCase();
    if (seen.has(normalized)) {
      return false;
    }
    seen.add(normalized);
  }

  return true;
};
