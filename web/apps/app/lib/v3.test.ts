import { act, createElement } from 'react';
import { hydrateRoot } from 'react-dom/client';
import { renderToString } from 'react-dom/server';
import { afterEach, expect, test, vi } from 'vitest';
import { V3Provider, useV3 } from '../providers/V3Provider';
import { isV3 } from './v3';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

function ReadV3() {
  return createElement('span', null, useV3() ? 'true' : 'false');
}

test('isV3 and V3Provider', async () => {
  expect(isV3({ flag: '1' })).toBe(true);
  expect(isV3({ flag: '0' })).toBe(false);
  expect(isV3({})).toBe(true);
  expect(isV3({ flag: 'true' })).toBe(true);
  expect(isV3({ force: '' })).toBe(false);
  expect(isV3({ force: 'true' })).toBe(false);
  expect(isV3({ flag: '1', force: '0' })).toBe(false);
  expect(isV3({ flag: '0', force: '1' })).toBe(true);
  // render <V3Provider initial={true}>, expect useV3() true on the server render and after hydration
  const view = createElement(V3Provider, {
    initial: true,
    children: createElement(ReadV3),
  });
  const html = renderToString(view);
  expect(html).toContain('true');

  const container = document.createElement('div');
  document.body.appendChild(container);
  container.innerHTML = html;
  const root = await act(async () =>
    hydrateRoot(
      container,
      createElement(V3Provider, {
        initial: true,
        children: createElement(ReadV3),
      })
    )
  );
  expect(container.querySelector('span')?.textContent).toBe('true');
  await act(async () => {
    root.unmount();
  });
  container.remove();
});

afterEach(() => {
  vi.unstubAllEnvs();
});

test('isV3 is always true for the oss edition', () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  expect(isV3({})).toBe(true);
  expect(isV3({ flag: '0' })).toBe(true);
  expect(isV3({ force: '0' })).toBe(true);
});
