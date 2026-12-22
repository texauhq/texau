import { Descendant, Element, Text } from 'slate';
import type { CustomElement, CustomText, ColumnBadgeElement, ParagraphElement } from './slate-types';
import type { TableColumn } from '@/services/types';

/**
 * Convert Slate document to {{columnId}} text format
 */
export const serialize = (nodes: Descendant[]): string => {
  return nodes
    .map((node) => {
      if (Element.isElement(node)) {
        if (node.type === 'column-badge') {
          const suffix = (node as ColumnBadgeElement).required === false ? '?' : '';
          return `{{${node.columnId}${suffix}}}`;
        }
        if (node.type === 'paragraph') {
          return node.children
            .map((child) => {
              if (Element.isElement(child) && child.type === 'column-badge') {
                const suffix = (child as ColumnBadgeElement).required === false ? '?' : '';
                return `{{${child.columnId}${suffix}}}`;
              }
              if (Text.isText(child)) {
                return child.text;
              }
              return '';
            })
            .join('');
        }
      }
      if (Text.isText(node)) {
        return node.text;
      }
      return '';
    })
    .join('\n');
};

/**
 * Convert {{columnId}} text to Slate document
 */
export const deserialize = (text: string, columns: TableColumn[]): CustomElement[] => {
  // Ensure text is always a string
  const safeText = typeof text === 'string' ? text : String(text ?? '');

  if (!safeText) {
    return [
      {
        type: 'paragraph',
        children: [{ text: '' }],
      },
    ];
  }

  const lines = text.split('\n');
  // Support UUID-like column IDs and fallback to any non-brace content inside {{...}}.
  // This is important for places like webhook bodies where users might type {{name}}
  // before a real column ID is inserted.
  const regex = /\{\{([^}]+)\}\}/g;

  return lines.map((line) => {
    const children: (CustomText | ColumnBadgeElement)[] = [];
    let lastIndex = 0;
    let match;

    // Find all {{columnId}} patterns in the line
    while ((match = regex.exec(line)) !== null) {
      const columnId = match[1];
      // Check if placeholder ends with ? (optional marker)
      const hasQuestionMark = columnId.endsWith('?');
      const actualColumnId = hasQuestionMark ? columnId.slice(0, -1) : columnId;
      const columnExists = columns.some((c) => c.id === actualColumnId);

      // Add text before the match
      if (match.index > lastIndex) {
        const textBefore = line.substring(lastIndex, match.index);
        if (textBefore) {
          children.push({ text: textBefore });
        }
      }

      // Add badge element if column exists
      if (columnExists) {
        children.push({
          type: 'column-badge',
          columnId: actualColumnId,
          required: !hasQuestionMark, // true if no ?, false if ? present
          children: [{ text: '' }],
        });
      } else {
        // If column doesn't exist, keep as text
        children.push({ text: match[0] });
      }

      lastIndex = regex.lastIndex;
    }

    // Add remaining text after last match
    if (lastIndex < line.length) {
      const remainingText = line.substring(lastIndex);
      if (remainingText) {
        children.push({ text: remainingText });
      }
    }

    // If no children were added, add empty text node
    if (children.length === 0) {
      children.push({ text: '' });
    }

    return {
      type: 'paragraph',
      children,
    } as ParagraphElement;
  });
};

/** Direct text inputs (not boolean/number/choice) take {{columnId}} placeholders in a template editor. */
export const isTemplateInput = (input: { type?: string; input_type?: string }): boolean =>
  input.input_type === 'direct' &&
  !['select', 'multi_select', 'dynamic_select', 'filter', 'boolean', 'number', 'integer', 'float'].includes(input.type ?? '');

/** A saved value that is exactly a known column id is shown as that column's badge. */
export const toEditorValue = (value: string, columns: TableColumn[]): string =>
  columns.some((c) => c.id === value) ? `{{${value}}}` : value;
