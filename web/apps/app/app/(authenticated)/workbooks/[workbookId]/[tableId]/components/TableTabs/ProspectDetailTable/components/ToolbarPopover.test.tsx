import { expect, it } from 'vitest';
import { TOOLBAR_POPOVER_POSITION as p } from './ToolbarPopover';

it('toolbar pop-ups share one placement', () => {
  expect(p).toMatchObject({ side: 'bottom', align: 'start', sideOffset: 8 });
});
