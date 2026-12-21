import { themeQuartz } from 'ag-grid-community';

const line = { color: 'var(--border)', width: 1, style: 'solid' } as const;
const font = 'var(--font-sans)';

/** One grid theme for the table page and the dashboard. Colours are Design 2.0 tokens. */
export const texauGridTheme = themeQuartz.withParams({
  backgroundColor: 'var(--background)',
  foregroundColor: 'var(--foreground)',
  headerBackgroundColor: 'var(--background)',
  headerTextColor: 'var(--muted-foreground)',
  borderColor: 'var(--border)',
  rowBorder: line,
  headerColumnBorder: line,
  columnBorder: line,
  fontFamily: font,
  headerFontFamily: font,
  cellFontFamily: font,
  fontSize: 14,
  headerFontSize: 12,
  headerFontWeight: 500,
  spacing: 4,
  borderRadius: 0,
  accentColor: 'var(--primary)',
});
