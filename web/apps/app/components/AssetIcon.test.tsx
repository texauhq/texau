import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { AssetIcon } from './AssetIcon';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

vi.mock('@/lib/publicUrls', () => ({
  resolveAssetUrl: (url: string) => `resolved:${url}`,
}));

afterEach(cleanup);

const fallback = <span>fallback</span>;

test('renders the resolved URL', () => {
  render(<AssetIcon src="https://cdn.example/a.png" alt="Logo" fallback={fallback} />);
  expect(screen.getByAltText('Logo').getAttribute('src')).toBe(
    'resolved:https://cdn.example/a.png'
  );
  expect(screen.queryByText('fallback')).toBeNull();
});

test.each([[''], [null], [undefined]])('shows the fallback for an empty URL (%s)', (src) => {
  render(<AssetIcon src={src} alt="Logo" fallback={fallback} />);
  expect(screen.getByText('fallback')).toBeTruthy();
  expect(screen.queryByRole('img')).toBeNull();
});

test('swaps to the fallback when the image fails, and retries for a new URL', () => {
  const { rerender } = render(
    <AssetIcon src="https://cdn.example/a.png" alt="Logo" fallback={fallback} />
  );
  fireEvent.error(screen.getByAltText('Logo'));
  expect(screen.getByText('fallback')).toBeTruthy();
  expect(screen.queryByRole('img')).toBeNull();

  rerender(<AssetIcon src="https://cdn.example/b.png" alt="Logo" fallback={fallback} />);
  expect(screen.getByAltText('Logo')).toBeTruthy();
});

test('renders nothing when there is no fallback', () => {
  const { container } = render(<AssetIcon src="" alt="Logo" />);
  expect(container.firstChild).toBeNull();
});

test('always has a size and loads lazily and asynchronously', () => {
  render(<AssetIcon src="https://cdn.example/a.png" alt="Logo" />);
  const img = screen.getByAltText('Logo');
  expect(img.getAttribute('width')).toBe('16');
  expect(img.getAttribute('height')).toBe('16');
  expect(img.getAttribute('loading')).toBe('lazy');
  expect(img.getAttribute('decoding')).toBe('async');
});

test('keeps a size the caller passes', () => {
  render(<AssetIcon src="https://cdn.example/a.png" alt="Logo" width={32} height={24} />);
  const img = screen.getByAltText('Logo');
  expect(img.getAttribute('width')).toBe('32');
  expect(img.getAttribute('height')).toBe('24');
});
