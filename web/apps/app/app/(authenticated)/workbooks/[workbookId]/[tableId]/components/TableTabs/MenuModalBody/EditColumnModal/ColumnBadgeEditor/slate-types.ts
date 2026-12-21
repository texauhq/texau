import { BaseEditor, Descendant } from 'slate';
import { ReactEditor } from 'slate-react';
import { HistoryEditor } from 'slate-history';

export type ParagraphElement = {
  type: 'paragraph';
  children: Descendant[];
};

export type ColumnBadgeElement = {
  type: 'column-badge';
  columnId: string;
  required: boolean; // true = {{columnId}}, false = {{columnId?}}
  children: CustomText[];
};

export type CustomElement = ParagraphElement | ColumnBadgeElement;

export type CustomText = {
  text: string;
};

export type CustomEditor = BaseEditor & ReactEditor & HistoryEditor;

declare module 'slate' {
  interface CustomTypes {
    Editor: CustomEditor;
    Element: CustomElement;
    Text: CustomText;
  }
}

