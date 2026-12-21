import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';

import { Command, CommandInput } from './command';

it('CommandInput opts out of the global exterior focus outline and highlights its wrapper border instead', () => {
  const html = renderToStaticMarkup(
    <Command>
      <CommandInput aria-label="Search" />
    </Command>,
  );

  // globals.css applies an exterior 2px outline + 2px offset to :focus-visible
  // elements lacking a ring utility, which clips against Command's overflow-hidden
  // and collides with adjacent elements.
  expect(html).toContain('data-slot="command-input"');
  expect(html).toContain('focus-visible:ring-0');
  expect(html).toContain('data-slot="command-input-wrapper"');
  expect(html).toContain('focus-within:border-ring');
});
