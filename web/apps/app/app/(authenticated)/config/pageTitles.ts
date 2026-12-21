/**
 * Maps a pathname to the title shown on the left of the app header,
 * so the user always knows which page they are on.
 *
 * Matching is longest-prefix first, so more specific routes win.
 * Individual table pages render their own header (with the table name)
 * via HeaderContext and never fall back to this map.
 */
const PAGE_TITLE_MAP: Array<{ prefix: string; title: string }> = [
  { prefix: '/workbooks', title: 'Workbooks' },
  { prefix: '/settings', title: 'Settings' },
  { prefix: '/schedulers', title: 'Schedulers' },
  { prefix: '/globalTemplates', title: 'Templates' },
  { prefix: '/dashboard', title: 'Dashboard' },
];

// Match longer prefixes first so nested routes resolve to the most specific entry.
const SORTED_PAGE_TITLES = [...PAGE_TITLE_MAP].sort(
  (a, b) => b.prefix.length - a.prefix.length
);

/**
 * Resolve the header title for a given pathname.
 * Falls back to a human-readable title derived from the first path segment
 * (e.g. '/create-workspace' -> 'Create Workspace') so routes without an
 * explicit mapping still show a meaningful heading instead of an empty one.
 */
export const getPageTitle = (pathname: string): string => {
  if (!pathname) return '';

  const match = SORTED_PAGE_TITLES.find(
    ({ prefix }) => pathname === prefix || pathname.startsWith(`${prefix}/`)
  );

  if (match) return match.title;

  const [segment] = pathname.split('/').filter(Boolean);
  if (!segment) return '';

  return segment
    .replace(/[-_]/g, ' ') // kebab / snake case -> spaces
    .replace(/([a-z])([A-Z])/g, '$1 $2') // camelCase -> spaced words
    .replace(/\b\w/g, (char) => char.toUpperCase()); // Title Case
};
