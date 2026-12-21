import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';
import { Badge } from './badge';

it('running, success, warning and destructive badges use the soft pair', () => {
  expect(renderToStaticMarkup(<Badge variant="running">Processing</Badge>)).toContain("bg-running-soft text-running");

  const success = renderToStaticMarkup(<Badge variant="success">ok</Badge>);
  expect(success).toContain('bg-success-soft text-success');
  expect(success).not.toContain('text-white');

  const warning = renderToStaticMarkup(<Badge variant="warning">wait</Badge>);
  expect(warning).toContain('bg-warning-soft text-warning');
  expect(warning).not.toContain('text-white');

  const destructive = renderToStaticMarkup(<Badge variant="destructive">bad</Badge>);
  expect(destructive).toContain('bg-destructive-soft text-destructive');
  expect(destructive).not.toContain('text-white');

  const subtle = renderToStaticMarkup(<Badge variant="success-subtle">ok</Badge>);
  expect(subtle).toBe(success);
});
