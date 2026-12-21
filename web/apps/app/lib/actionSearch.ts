export const ACTIVE_ACTIONS_FILTER = { isActive: true } as const;

// Static synonym table. If the catalogue carries synonyms, move this to action metadata (actionLabels.tags).
const SYNONYMS: [string[], string[]][] = [
  [['work email', 'business email', 'email address'], ['email finder', 'find email']],
  [['phone', 'mobile', 'cell'], ['phone', 'mobile']],
  [['company info', 'firmographic', 'company data'], ['company enrich']],
  [['person', 'people', 'contact info'], ['person enrich', 'profile']],
  [['verify', 'valid', 'bounce'], ['verif', 'validat']],
  [['crm'], ['hubspot', 'salesforce']],
  [['website', 'domain', 'url'], ['domain', 'website']],
];

/** The query plus up to 2 synonym terms (first matching table entry wins). */
export function searchTerms(q: string): string[] {
  const query = q.trim();
  const lower = query.toLowerCase();
  const hit = SYNONYMS.find(([keys]) => keys.some((k) => new RegExp(`\\b${k}\\b`).test(lower)));
  const seen = new Set<string>();
  return [query, ...(hit?.[1] ?? [])].filter((t) => !seen.has(t.toLowerCase()) && seen.add(t.toLowerCase())).slice(0, 3);
}

/** Merge per-term results by id: direct hits first, then synonym hits ordered by `rank`. */
export function mergeSearchResults<T extends { id: string; displayName?: string }>(
  lists: T[][],
  rank: (name: string | undefined) => number
): T[] {
  const [direct = [], ...rest] = lists;
  const seen = new Set(direct.map((a) => a.id));
  const extra: T[] = [];
  for (const a of rest.flat()) {
    if (!seen.has(a.id)) {
      seen.add(a.id);
      extra.push(a);
    }
  }
  return [...direct, ...extra.sort((a, b) => rank(a.displayName) - rank(b.displayName))];
}
