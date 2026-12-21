import { expect, test } from 'vitest';
import { templatePreviewHref, templateUseHref } from './v3Paths';

test('old template preview opens the new preview', () => {
  expect(templatePreviewHref('tpl_people')).toBe('/templates/tpl_people');
});

test('old template use opens the new use screen', () => {
  expect(templateUseHref('tpl_people')).toBe('/templates/tpl_people/use');
});
