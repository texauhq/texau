/**
 * Normalizes a string for comparison by trimming, lowercasing, and removing special characters.
 * This helps match strings with variations like "First Name" vs "first_name" vs "firstName".
 *
 * @param str - The string to normalize
 * @returns The normalized string with spaces, hyphens, underscores, and special characters removed
 *
 * @example
 * normalizeStringForComparison("First Name") // "firstname"
 * normalizeStringForComparison("first_name") // "firstname"
 * normalizeStringForComparison("firstName") // "firstname"
 */
export function normalizeStringForComparison(str: string): string {
  return str
    .trim()
    .toLowerCase()
    .replace(/[\s\-_]+/g, "") // Remove spaces, hyphens, and underscores
    .replace(/[^\w]/g, ""); // Remove any remaining non-word characters
}
