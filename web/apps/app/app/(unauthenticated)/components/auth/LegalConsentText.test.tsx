import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, test } from 'vitest';
import { LegalConsentText } from './LegalConsentText';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

afterEach(cleanup);

test('both URLs link both documents', () => {
  const { container } = render(
    <LegalConsentText termsUrl="https://x.example/t" privacyUrl="https://x.example/p" />
  );
  expect(container.textContent).toBe('I agree to the terms of service and privacy policy.');
  expect(screen.getByRole('link', { name: 'terms of service' }).getAttribute('href')).toBe(
    'https://x.example/t'
  );
  expect(screen.getByRole('link', { name: 'privacy policy' }).getAttribute('href')).toBe(
    'https://x.example/p'
  );
});

test('one URL links only that document and the sentence still reads correctly', () => {
  const { container } = render(
    <LegalConsentText termsUrl={undefined} privacyUrl="https://x.example/p" />
  );
  expect(container.textContent).toBe('I agree to the privacy policy.');
  expect(screen.getAllByRole('link')).toHaveLength(1);
  cleanup();
  const terms = render(<LegalConsentText termsUrl="https://x.example/t" privacyUrl="" />);
  expect(terms.container.textContent).toBe('I agree to the terms of service.');
  expect(screen.getAllByRole('link')).toHaveLength(1);
});

test('neither URL renders no link', () => {
  render(<LegalConsentText termsUrl={undefined} privacyUrl={undefined} />);
  expect(screen.queryByRole('link')).toBeNull();
});
