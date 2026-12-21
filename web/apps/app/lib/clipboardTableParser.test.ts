import { expect, test, describe } from 'vitest';
import { parseTabularClipboard } from './clipboardTableParser';

describe('parseTabularClipboard', () => {
  test('parses multi-row TSV into a 2D string array', () => {
    expect(parseTabularClipboard('a\tb\nc\td')).toEqual([
      ['a', 'b'],
      ['c', 'd'],
    ]);
  });

  test('parses quoted TSV and CSV cells containing embedded newlines and escaped quotes', () => {
    const tsv = '"line 1\nline 2"\t"say ""hi"""\nplain\t"another\r\nline"';
    expect(parseTabularClipboard(tsv)).toEqual([
      ['line 1\nline 2', 'say "hi"'],
      ['plain', 'another\nline'],
    ]);

    const csv = '"hello\nworld","a""b"\n1,2';
    expect(parseTabularClipboard(csv)).toEqual([
      ['hello\nworld', 'a"b'],
      ['1', '2'],
    ]);
  });

  test('strips trailing empty newline from Google Sheets/Excel copy', () => {
    expect(parseTabularClipboard('a\tb\n')).toEqual([['a', 'b']]);
    expect(parseTabularClipboard('a\tb\r\nc\td\r\n')).toEqual([
      ['a', 'b'],
      ['c', 'd'],
    ]);
  });

  test('detects CSV when no tabs are present and commas separate multiple columns across rows', () => {
    expect(parseTabularClipboard('a,b\nc,d')).toEqual([
      ['a', 'b'],
      ['c', 'd'],
    ]);
    expect(parseTabularClipboard('"Smith, John",acme.com\n"Doe, Jane",example.com')).toEqual([
      ['Smith, John', 'acme.com'],
      ['Doe, Jane', 'example.com'],
    ]);
  });

  test('keeps single-cell text with commas intact as a single cell', () => {
    expect(parseTabularClipboard('San Francisco, CA')).toEqual([['San Francisco, CA']]);
    expect(parseTabularClipboard('"Austin, TX"')).toEqual([['Austin, TX']]);
  });

  test('handles empty input and whitespace-only newlines', () => {
    expect(parseTabularClipboard('')).toEqual([]);
    expect(parseTabularClipboard('\n')).toEqual([]);
    expect(parseTabularClipboard('\r\n')).toEqual([]);
  });

  test('preserves single-column multi-row quoted values with embedded newlines', () => {
    expect(parseTabularClipboard('"row 1\nline 2"\nrow 2\n')).toEqual([
      ['row 1\nline 2'],
      ['row 2'],
    ]);
  });
});
