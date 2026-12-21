export type GridKeyAction = 'open' | 'toggle' | 'run' | null;

type GridKeyEvent = { key: string; metaKey?: boolean; ctrlKey?: boolean; target?: EventTarget | null };

function isInteractiveTarget(target: GridKeyEvent['target']) {
  return target instanceof Element && Boolean(target.closest(
    'button,a,input,select,textarea,[contenteditable]:not([contenteditable=false]),[role=button],[role=checkbox],[role=dialog],[role=menu],.ag-menu',
  ));
}

/** Maps a grid cell key press to a row action. Ignored while a cell is being edited. */
export function gridKeyAction(
  event: GridKeyEvent,
  isEditing: boolean
): GridKeyAction {
  if (isEditing || isInteractiveTarget(event.target)) return null;
  if (event.key === 'Enter') return event.metaKey || event.ctrlKey ? 'run' : 'open';
  if (event.key === ' ') return 'toggle';
  return null;
}

/** Reserve row shortcuts before AG Grid starts editing the focused cell. */
export function suppressGridKey(event: Parameters<typeof gridKeyAction>[0], editing: boolean, v3: boolean) {
  if (!editing && (event.key === 'Enter' || event.key === ' ') && isInteractiveTarget(event.target)) return true;
  const action = gridKeyAction(event, editing);
  return action === 'toggle' || (v3 && action === 'run');
}

/** Let native gutter buttons activate and visit each button before returning to grid navigation. */
export function suppressGutterKey(event: Pick<KeyboardEvent, 'key' | 'shiftKey' | 'target' | 'preventDefault'> &
  Partial<Pick<KeyboardEvent, 'ctrlKey' | 'metaKey'>>) {
  const target = event.target as HTMLElement | null;
  const cell = target?.closest?.('.texau-gutter-cell, .texau-gutter-header');
  if (!cell) return false;
  const button = target?.closest('button');
  if (event.key !== 'Tab') {
    if (button && event.key === 'Enter' && (event.ctrlKey || event.metaKey)) event.preventDefault();
    return Boolean(button && (event.key === 'Enter' || event.key === ' '));
  }
  const buttons = Array.from(cell.querySelectorAll<HTMLButtonElement>('button:not(:disabled)'));
  const index = button ? buttons.indexOf(button) : -1;
  const next = index < 0
    ? buttons[event.shiftKey ? buttons.length - 1 : 0]
    : buttons[index + (event.shiftKey ? -1 : 1)];
  if (!next) return false;
  event.preventDefault();
  next.focus();
  return true;
}
