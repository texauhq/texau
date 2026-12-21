import { toast } from '@repo/design-system/components/ui/sonner';

/**
 * Cached web search keywords array to avoid repeated parsing
 */
let cachedKeywords: string[] | null = null;

/**
 * Get web search keywords from environment variable with caching
 */
function getWebSearchKeywords(): string[] {
  if (cachedKeywords !== null) {
    return cachedKeywords;
  }

  const keywordsEnv = process.env.NEXT_PUBLIC_WEB_SEARCH_KEYWORDS;
  if (!keywordsEnv) {
    cachedKeywords = [];
    return cachedKeywords;
  }

  cachedKeywords = keywordsEnv
    .split(',')
    .map(k => k.trim())
    .filter(Boolean);

  return cachedKeywords;
}

/**
 * Escape special regex characters
 */
function escapeRegex(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/**
 * Detect if text contains web search keywords using word boundaries
 * to avoid false positives from partial matches
 */
export function detectsWebSearchKeywords(text: string): boolean {
  if (!text) {
    return false;
  }

  const keywords = getWebSearchKeywords();
  if (keywords.length === 0) {
    return false;
  }

  return keywords.some(keyword => {
    const escapedKeyword = escapeRegex(keyword);
    // Use word boundaries to avoid matching substrings inside larger words
    const regex = new RegExp(`\\b${escapedKeyword}\\b`, 'i');
    return regex.test(text);
  });
}

/**
 * Check if web search is required for the given prompts (silent validation)
 * Returns true if validation passes, false if web search is needed but not enabled
 * Does NOT show toast - use this for reactive validation in useEffect
 */
export function checkWebSearchRequirement(
  prompts: string[],
  needsWebSearch: boolean
): boolean {
  const promptsToCheck = prompts.filter(p => p && p.trim());
  const needsWebSearchDetected = promptsToCheck.some(prompt =>
    detectsWebSearchKeywords(prompt)
  );

  if (needsWebSearchDetected && !needsWebSearch) {
    return false;
  }
  return true;
}

/**
 * Validate that web search is enabled when prompts contain web search keywords
 * Shows error toast if validation fails - use this for user actions (button clicks, etc.)
 */
export function validateWebSearchRequirement(
  prompts: string[],
  needsWebSearch: boolean
): boolean {
  const isValid = checkWebSearchRequirement(prompts, needsWebSearch);

  if (!isValid) {
    toast.error(
      'Web search needs to be enabled for this prompt. Please enable "Does this prompt need to search the web?" toggle to search the internet.'
    );
  }

  return isValid;
}
