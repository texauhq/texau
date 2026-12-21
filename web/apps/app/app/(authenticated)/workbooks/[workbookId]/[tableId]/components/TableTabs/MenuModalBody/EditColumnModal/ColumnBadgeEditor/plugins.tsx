import { Editor, Element, Range, Transforms } from 'slate';
import type { CustomEditor } from './slate-types';
import { serialize, deserialize } from './serialization';
import type { TableColumn } from '@/services/types';

/**
 * Plugin to make column badges inline and void elements
 */
export const withColumnBadges = (editor: CustomEditor): CustomEditor => {
  const { isInline, isVoid } = editor;

  editor.isInline = (element) => {
    return element.type === 'column-badge' ? true : isInline(element);
  };

  editor.isVoid = (element) => {
    return element.type === 'column-badge' ? true : isVoid(element);
  };

  return editor;
};

/**
 * Plugin to handle slash commands and badge deletion
 * Note: The actual dropdown trigger is handled in main component
 * This plugin ensures proper slash character handling and badge deletion
 */
export const withSlashCommand = (editor: CustomEditor): CustomEditor => {
  const { deleteBackward, deleteForward } = editor;

  // Handle backspace to delete entire badge
  editor.deleteBackward = (unit) => {
    const { selection } = editor;

    if (selection && Range.isCollapsed(selection)) {
      // Get point before cursor
      const before = Editor.before(editor, selection.anchor);

      if (before) {
        // Try to get node at before point
        try {
          const [beforeNode] = Editor.node(editor, before);

          // If node before cursor is a badge, delete it
          if (Element.isElement(beforeNode) && beforeNode.type === 'column-badge') {
            // Find path to this badge node
            const badgePath = Editor.path(editor, before);
            Transforms.removeNodes(editor, { at: badgePath });
            return;
          }
        } catch (error) {
          // If we can't get node, continue with default behavior
        }
      }
    }

    deleteBackward(unit);
  };

  // Handle delete key to delete entire badge
  editor.deleteForward = (unit) => {
    const { selection } = editor;

    if (selection && Range.isCollapsed(selection)) {
      // Get point after cursor
      const after = Editor.after(editor, selection.anchor);

      if (after) {
        // Try to get node at after point
        try {
          const [afterNode] = Editor.node(editor, after);

          // If node after cursor is a badge, delete it
          if (Element.isElement(afterNode) && afterNode.type === 'column-badge') {
            // Find path to this badge node
            const badgePath = Editor.path(editor, after);
            Transforms.removeNodes(editor, { at: badgePath });
            return;
          }
        } catch (error) {
          // If we can't get node, continue with default behavior
        }
      }
    }

    deleteForward(unit);
  };

  return editor;
};

/**
 * Insert a column badge at current cursor position
 */
export const insertColumnBadge = (editor: CustomEditor, columnId: string) => {
  const badge = {
    type: 'column-badge' as const,
    columnId,
    required: true, // Default to required (no ? suffix)
    children: [{ text: '' }],
  };

  Transforms.insertNodes(editor, badge);
  Transforms.move(editor);
};

/**
 * Insert a JSON field at the end of the JSON object (before closing brace)
 * This replicates the upsertJsonBodyMappingEntry logic but works directly with the editor
 * for immediate feedback without state update lag
 */
export const insertJsonFieldAtEnd = (editor: CustomEditor, fieldName: string, columnId: string, columns: TableColumn[]) => {
  // Get current editor content as string
  const currentContent = serialize(editor.children);

  // Escape quotes in field name
  const safeKey = fieldName.replace(/"/g, '\\"');
  const token = `{{${columnId}}}`;
  const entry = `"${safeKey}": "${token}"`;

  const trimmed = (currentContent ?? '').trim();
  let newContent: string;

  if (!trimmed) {
    // Empty: create new JSON object
    newContent = `{\n  ${entry}\n}`;
  } else if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
    // JSON object: insert before closing brace
    const beforeBrace = trimmed.slice(0, -1).trimEnd();
    const isEmptyObject = beforeBrace === '{';
    const needsComma = !isEmptyObject && !beforeBrace.trimEnd().endsWith(',');

    newContent = `${beforeBrace}${isEmptyObject ? '' : needsComma ? ',' : ''}\n  ${entry}\n}`;
  } else {
    // Non-JSON: just append
    newContent = `${currentContent}${currentContent.endsWith('\n') ? '' : '\n'}${entry}`;
  }

  // Deserialize and replace editor content
  const newNodes = deserialize(newContent, columns);

  // Use withoutNormalizing to prevent intermediate renders
  Editor.withoutNormalizing(editor, () => {
    // Deselect to avoid selection errors
    const { ReactEditor } = require('slate-react');
    ReactEditor.deselect(editor);

    // Remove all existing content
    while (editor.children.length > 0) {
      Transforms.removeNodes(editor, { at: [editor.children.length - 1] });
    }

    // Insert new content
    Transforms.insertNodes(editor, newNodes, { at: [0] });
  });

  // Normalize after all operations
  Editor.normalize(editor, { force: true });
};

/**
 * Remove "/" character and any search text typed after it before inserting badge
 * This handles the case where user types "/nam" to search for "name" column
 */
export const removeSlashCharacter = (editor: CustomEditor) => {
  const { selection } = editor;

  if (selection && Range.isCollapsed(selection)) {
    // Get current block
    const blockEntry = Editor.above(editor, {
      at: selection,
      match: (n) => Element.isElement(n) && Editor.isBlock(editor, n),
    });

    if (!blockEntry) return;

    // Iterate through block to find last "/" before cursor
    // We need to iterate through actual nodes (not serialized string) to handle inline badges correctly
    let currentPoint = selection.anchor;
    let charactersToCheck = 100; // Check up to 100 characters before cursor (should be enough)
    let slashPoint: { path: number[]; offset: number } | null = null;
    let totalCharactersChecked = 0;

    while (charactersToCheck > 0 && totalCharactersChecked < 200) {
      try {
        // Try to get character at current position (moving backward)
        const previousPoint = Editor.before(editor, currentPoint, { unit: 'character' });

        if (!previousPoint) break;

        // Get node at this position
        const [node] = Editor.node(editor, previousPoint);

        // Check if this node is a text node
        if ('text' in node && typeof node.text === 'string') {
          const textNodePath = Editor.path(editor, previousPoint);
          const textOffset = previousPoint.offset;

          // Check characters in this text node before cursor
          const textToCheck = node.text.slice(0, textOffset + 1);

          // Search for "/" from right to left in this text segment
          for (let i = textToCheck.length - 1; i >= 0; i--) {
            if (textToCheck[i] === '/') {
              // Found slash! Calculate its exact position
              slashPoint = { path: textNodePath, offset: i };
              break;
            }
            charactersToCheck--;
            totalCharactersChecked++;
          }

          if (slashPoint) break;
        }

        currentPoint = previousPoint;
      } catch (error) {
        // If we can't go further back, stop
        break;
      }
    }

    if (slashPoint) {
      // Create range from slash to cursor and delete
      const range = { anchor: slashPoint, focus: selection.anchor };
      Transforms.delete(editor, { at: range });
    }
  }
};
