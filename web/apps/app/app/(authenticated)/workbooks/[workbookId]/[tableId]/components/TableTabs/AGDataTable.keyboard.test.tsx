import { expect, test, vi } from 'vitest';
import { gridKeyAction, suppressGridKey, suppressGutterKey } from './gridKeyAction';

test('Enter opens the row', () => expect(gridKeyAction({ key: 'Enter' }, false)).toBe('open'));
test('Space toggles selection', () => expect(gridKeyAction({ key: ' ' }, false)).toBe('toggle'));
test('Cmd+Enter and Ctrl+Enter run the row', () => {
  expect(gridKeyAction({ key: 'Enter', metaKey: true }, false)).toBe('run');
  expect(gridKeyAction({ key: 'Enter', ctrlKey: true }, false)).toBe('run');
});
test('keys are ignored while editing', () => {
  expect(gridKeyAction({ key: 'Enter' }, true)).toBeNull();
  expect(gridKeyAction({ key: ' ' }, true)).toBeNull();
});
test('other keys do nothing', () => expect(gridKeyAction({ key: 'a' }, false)).toBeNull());

test.each([
  '<input />',
  '<textarea></textarea>',
  '<button role="checkbox"></button>',
  '<a href="/workbooks"></a>',
  '<div contenteditable="true"><span></span></div>',
  '<div role="dialog"><div tabindex="0"></div></div>',
  '<div role="menu"><div role="menuitem"></div></div>',
])('row shortcuts leave controls and menus alone in %s', (html) => {
  const cell = document.createElement('div');
  cell.innerHTML = html;
  const target = cell.querySelector(':not(:has(*))');
  for (const event of [new KeyboardEvent('keydown', { key: ' ' }), new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true })]) {
    Object.defineProperty(event, 'target', { value: target });
    expect(gridKeyAction(event, false)).toBeNull();
    expect(suppressGridKey(event, false, true)).toBe(true);
  }
});

test('Ctrl+Enter on a gutter button does not activate the button', () => {
  const cell = document.createElement('div');
  cell.className = 'texau-gutter-cell';
  cell.innerHTML = '<button>Run</button>';
  const preventDefault = vi.fn();
  const target = cell.querySelector('button');
  expect(suppressGutterKey({ key: 'Enter', ctrlKey: true, shiftKey: false, target, preventDefault })).toBe(true);
  expect(preventDefault).toHaveBeenCalledOnce();
});

test('reserves the run shortcut before an editable cell starts editing', () => {
  expect(suppressGridKey({ key: 'Enter', ctrlKey: true }, false, true)).toBe(true);
  expect(suppressGridKey({ key: 'Enter' }, false, true)).toBe(false);
  expect(suppressGridKey({ key: 'Enter', metaKey: true }, true, true)).toBe(false);
  expect(suppressGridKey({ key: 'Enter', metaKey: true }, false, false)).toBe(false);
});

test('Tab reaches each action in the focused gutter cell before moving to the next grid cell', () => {
  const cell = document.createElement('div');
  cell.className = 'texau-gutter-cell';
  cell.tabIndex = -1;
  cell.innerHTML = '<button>Open</button><button>History</button>';
  document.body.append(cell);
  try {
    const [open, history] = cell.querySelectorAll('button');
    const tab = (target: HTMLElement, shiftKey = false) => suppressGutterKey({
      key: 'Tab', shiftKey, target, preventDefault() {},
    });
    expect(tab(cell)).toBe(true);
    expect(document.activeElement).toBe(open);
    expect(tab(open)).toBe(true);
    expect(document.activeElement).toBe(history);
    expect(tab(history)).toBe(false);
    expect(tab(history, true)).toBe(true);
    expect(document.activeElement).toBe(open);
  } finally {
    cell.remove();
  }
});
