import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';

import { Input } from './input';

it('two inputs without ids get different aria-describedby targets that exist', () => {
  const html = renderToStaticMarkup(
    <>
      <Input stateMessage="one" state="error" />
      <Input stateMessage="two" state="error" />
    </>,
  );
  const described = [...html.matchAll(/aria-describedby="([^"]+)"/g)].map((m) => m[1]);
  expect(described).toHaveLength(2);
  expect(described[0]).not.toBe(described[1]);
  for (const id of described) expect(html).toContain(`id="${id}"`);
});
