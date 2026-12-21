import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { SlackFieldsInput, decodeSlackFields, dropUnpickedSlackDeps, encodeSlackFields } from './SlackFieldsInput';

vi.mock('@repo/design-system/components/ui/multi-select', () => ({
  MultiSelect: (p: { options: { value: string; label: string }[]; value: string[]; onChange: (v: string[]) => void }) => (
    <div>
      {p.options.map(o => (
        <button key={o.value} data-testid={`opt-${o.value}`} onClick={() => p.onChange([...p.value, o.value])}>{o.label}</button>
      ))}
    </div>
  ),
}));

afterEach(cleanup);

const mk = (id: string, displayName: string, columnType = 'static', columnOrder = 0, isOutgoing?: boolean) =>
  ({ id, name: displayName, displayName, columnType, columnOrder, isOutgoing }) as never;
const cols = [mk('a', 'Company', 'static', 1), mk('b', 'Title', 'static', 2), mk('c', 'Email', 'derived', 3)];

test('encodes picked columns in table order with optional refs', () => {
  expect(JSON.parse(encodeSlackFields(cols, ['c', 'a']))).toEqual([
    { label: 'Company', value: '{{a?}}' },
    { label: 'Email', value: '{{c?}}' },
  ]);
});

test('all-except mode saves every other column', () => {
  const onChange = vi.fn();
  render(<SlackFieldsInput columns={cols} value="" onChange={onChange} title="" />);
  fireEvent.click(screen.getByRole('switch'));
  fireEvent.click(screen.getByTestId('opt-b'));
  expect(JSON.parse(onChange.mock.calls.at(-1)![0])).toEqual([
    { label: 'Company', value: '{{a?}}' },
    { label: 'Email', value: '{{c?}}' },
  ]);
});

test('does not offer the Slack column itself, output columns or columns that send data out', () => {
  const all = [
    ...cols,
    mk('s', 'Other Slack', 'processor', 4, true),
    mk('o', 'Out', 'out', 5),
    mk('w', 'Push to HubSpot', 'processor', 6, true),
  ];
  render(<SlackFieldsInput columns={all} selfColumnId="a" value="" onChange={vi.fn()} title="" />);
  expect(['b', 'c'].every(id => screen.queryByTestId(`opt-${id}`))).toBe(true);
  for (const id of ['a', 's', 'o', 'w']) expect(screen.queryByTestId(`opt-${id}`)).toBeNull();
});

test('offers AI, HTTP, enrichment and waterfall outputs', () => {
  const all = [mk('ai', 'AI summary', 'processor', 1), mk('h', 'HTTP', 'processor', 2), mk('e', 'Email', 'datasource', 3), mk('wf', 'Phone', 'derived', 4)];
  render(<SlackFieldsInput columns={all} value="" onChange={vi.fn()} title="" />);
  for (const id of ['ai', 'h', 'e', 'wf']) expect(screen.getByTestId(`opt-${id}`)).toBeTruthy();
});

test('un-picked fields leave depends_on unless another input still uses them', () => {
  const old = encodeSlackFields(cols, ['a', 'b', 'c']);
  const mapping = { fields: encodeSlackFields(cols, ['a']), text: 'New lead {{c}}', channel: 'C1' };
  expect(dropUnpickedSlackDeps(['a', 'b', 'c', 'x'], { fields: old }, mapping)).toEqual(['a', 'c', 'x']);
  expect(dropUnpickedSlackDeps(['a', 'b'], undefined, mapping)).toEqual(['a', 'b']);
  expect(dropUnpickedSlackDeps(['a', 'b'], { fields: 'not json' }, mapping)).toEqual(['a', 'b']);
});

// A removed Blocks column is no longer an optional input, so left in depends_on it would stop
// the alert with condition_not_met on every row where that column is empty.
test('a removed Blocks column leaves depends_on, a kept one stays', () => {
  expect(dropUnpickedSlackDeps(['a', 'k'], { blocks: 'k' }, { text: 'Hi {{a}}' })).toEqual(['a']);
  expect(dropUnpickedSlackDeps(['a', 'k'], { blocks: 'k' }, { text: 'Hi {{a}}', blocks: 'k' })).toEqual(['a', 'k']);
  expect(dropUnpickedSlackDeps(['a', 'k'], { blocks: 'k' }, { text: 'Hi {{k}}' })).toEqual(['a', 'k']);
});

test('prefills fields picker and tolerates bad JSON', () => {
  expect(decodeSlackFields('[{"label":"Company","value":"{{a?}}"}]')).toEqual(['a']);
  expect(decodeSlackFields('not json')).toEqual([]);
  expect(decodeSlackFields(undefined)).toEqual([]);
  render(<SlackFieldsInput columns={cols} value="not json" onChange={vi.fn()} title="" />);
  expect(screen.getByTestId('opt-a')).toBeTruthy();
});

test('preview shows title and label/value pairs from the preview row', () => {
  const value = encodeSlackFields(cols, ['a', 'b']);
  render(<SlackFieldsInput columns={cols} value={value} onChange={vi.fn()} title="New lead" previewRow={{ a: { value: 'Acme' }, b: { value: '' } }} />);
  const preview = within(screen.getByLabelText('Slack message preview'));
  expect(preview.getByText('New lead')).toBeTruthy();
  expect(preview.getByText('Company')).toBeTruthy();
  expect(preview.getByText('Acme')).toBeTruthy();
  expect(preview.queryByText('Title')).toBeNull();
});

test('preview title shows the row value for column refs', () => {
  const value = encodeSlackFields(cols, ['b']);
  render(<SlackFieldsInput columns={cols} value={value} onChange={vi.fn()} title="Lead {{a}} / {{x?}}" previewRow={{ a: { value: 'Acme' }, b: { value: 'CEO' } }} />);
  const preview = within(screen.getByLabelText('Slack message preview'));
  expect(preview.getByText('Lead Acme /')).toBeTruthy();
  expect(preview.queryByText(/\{\{/)).toBeNull();
});

test('preview warns when custom Blocks are set', () => {
  render(<SlackFieldsInput columns={cols} value="" onChange={vi.fn()} title="x" hasBlocks />);
  expect(screen.getByText('Custom Blocks are set, so these fields are not sent.')).toBeTruthy();
});
