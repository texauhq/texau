/**
 * Search highlight helpers
 *
 * The prospect table search runs server-side, so the rows on screen already match
 * the active search term. This context carries the committed term down to the cell
 * renderer so matching substrings can be visually highlighted, without regenerating
 * AG Grid column defs (which would reset column widths/state).
 */

import { createContext, useContext, type ReactNode } from 'react';

/** The committed search term used to highlight matching text in cells. Empty when not searching. */
export const SearchHighlightContext = createContext<string>('');

export const useSearchHighlight = (): string => useContext(SearchHighlightContext);

/** Escapes regex special characters so the term is matched literally. */
const escapeRegExp = (value: string): string => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * Splits `text` on case-insensitive occurrences of `term` and wraps each match in a
 * <mark>. Returns the original string untouched when there is no term or no match.
 */
export const highlightMatches = (text: string, term: string): ReactNode => {
    const trimmed = term.trim();
    if (!trimmed || !text) return text;

    let regex: RegExp;
    try {
        regex = new RegExp(`(${escapeRegExp(trimmed)})`, 'gi');
    } catch {
        return text;
    }

    const parts = text.split(regex);
    if (parts.length === 1) return text;

    const lowerTerm = trimmed.toLowerCase();
    return parts.map((part, index) =>
        part.toLowerCase() === lowerTerm ? (
            // Index key is safe here: the split output order is stable for a given text/term.
            // biome-ignore lint/suspicious/noArrayIndexKey: stable split output
            <mark key={index} className="rounded-[2px] bg-primary/24 px-0.5 text-inherit">
                {part}
            </mark>
        ) : (
            part
        )
    );
};
