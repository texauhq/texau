import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { AuthenticationTab } from './AuthenticationTab';
import { webhookAuthKey } from './webhookAuthUtils';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

vi.mock('@repo/design-system/components/ui/select', () => ({
  Select: ({ value, onValueChange, children }: any) => (
    <select aria-label="Authentication Type" value={value} onChange={(e) => onValueChange(e.target.value)}>
      {children}
    </select>
  ),
  SelectTrigger: () => null,
  SelectValue: () => null,
  SelectContent: ({ children }: any) => <>{children}</>,
  SelectItem: ({ value, children }: any) => <option value={value}>{children}</option>,
}));

afterEach(cleanup);

function lastCall(fn: ReturnType<typeof vi.fn>) {
  return fn.mock.calls[fn.mock.calls.length - 1]?.[0];
}

test('choosing bearer sends type bearer and the typed secret, and names the header', () => {
  const onAuthChange = vi.fn();
  render(<AuthenticationTab onAuthChange={onAuthChange} />);
  fireEvent.change(screen.getByLabelText('Authentication Type'), { target: { value: 'bearer' } });
  expect(screen.getAllByText(/X-Webhook-Signature/, { selector: 'code' }).length).toBeGreaterThan(0);
  fireEvent.change(screen.getByLabelText('Secret Token'), { target: { value: 'a-long-enough-secret' } });
  expect(lastCall(onAuthChange)).toEqual({ type: 'bearer', header: '', secret: 'a-long-enough-secret' });
});

test('a secret under 16 characters shows an error and reports invalid', () => {
  const onValidityChange = vi.fn();
  render(<AuthenticationTab initialAuth={{ type: 'bearer' }} onValidityChange={onValidityChange} />);
  fireEvent.change(screen.getByLabelText('Secret Token'), { target: { value: 'short' } });
  expect(screen.getByRole('alert').textContent).toMatch(/at least 16 characters/);
  expect(lastCall(onValidityChange)).toBe(false);
  fireEvent.change(screen.getByLabelText('Secret Token'), { target: { value: 'x'.repeat(16) } });
  expect(screen.queryByRole('alert')).toBeNull();
  expect(lastCall(onValidityChange)).toBe(true);
});

test('a stored secret shows as set and is not sent unless replaced', () => {
  const onAuthChange = vi.fn();
  const onValidityChange = vi.fn();
  render(
    <AuthenticationTab
      initialAuth={{ type: 'bearer', secretSet: true }}
      onAuthChange={onAuthChange}
      onValidityChange={onValidityChange}
    />
  );
  expect(screen.getByText('Secret is set.')).toBeTruthy();
  expect(lastCall(onAuthChange)).toEqual({ type: 'bearer', header: '' });
  expect(lastCall(onValidityChange)).toBe(true);
  fireEvent.change(screen.getByLabelText('Secret Token'), { target: { value: 'replacement-secret-123' } });
  expect(lastCall(onAuthChange)).toEqual({ type: 'bearer', header: '', secret: 'replacement-secret-123' });
});

test('a legacy api-key webhook opens as bearer', () => {
  const onAuthChange = vi.fn();
  render(<AuthenticationTab initialAuth={{ type: 'api-key', secretSet: true }} onAuthChange={onAuthChange} />);
  expect(lastCall(onAuthChange)).toEqual({ type: 'bearer', header: '' });
});

test('an untouched stored secret is not an unsaved change', () => {
  expect(webhookAuthKey({ type: 'bearer', secretSet: true })).toBe(webhookAuthKey({ type: 'bearer' }));
  expect(webhookAuthKey({ type: 'api-key', secretSet: true })).toBe(webhookAuthKey({ type: 'bearer' }));
  expect(webhookAuthKey({ type: 'bearer', secret: 'x'.repeat(16) })).not.toBe(webhookAuthKey({ type: 'bearer' }));
  expect(webhookAuthKey({ type: 'hmac_sha1', header: 'X-Hub-Signature' })).not.toBe(
    webhookAuthKey({ type: 'hmac_sha1', header: 'X-Custom' })
  );
  expect(webhookAuthKey(null)).toBe(webhookAuthKey({ type: 'none' }));
});

test('supports hmac_sha1, hmac_sha256_base64, hmac_calendly and custom signature header', () => {
  const onAuthChange = vi.fn();
  render(<AuthenticationTab onAuthChange={onAuthChange} />);

  fireEvent.change(screen.getByLabelText('Authentication Type'), { target: { value: 'hmac_sha256_base64' } });
  fireEvent.change(screen.getByLabelText('Signature Header (optional)'), { target: { value: 'Typeform-Signature' } });
  fireEvent.change(screen.getByLabelText('Secret Token'), { target: { value: 'typeform-secret-1234' } });

  expect(lastCall(onAuthChange)).toEqual({
    type: 'hmac_sha256_base64',
    header: 'Typeform-Signature',
    secret: 'typeform-secret-1234',
  });
});

test('clicking a vendor preset pre-fills auth type, signature header, and setup instructions', () => {
  const onAuthChange = vi.fn();
  render(<AuthenticationTab onAuthChange={onAuthChange} />);

  fireEvent.click(screen.getByRole('button', { name: 'Calendly' }));
  expect(lastCall(onAuthChange)).toEqual({
    type: 'hmac_calendly',
    header: 'Calendly-Webhook-Signature',
  });
  expect(screen.getByText(/Calendly setup/)).toBeTruthy();
  expect(screen.getByText(/signing_key/)).toBeTruthy();
});

test('clearing a custom signature header sends header: "" so backend clears it', () => {
  const onAuthChange = vi.fn();
  render(
    <AuthenticationTab
      initialAuth={{ type: 'hmac', header: 'X-Custom-Signature', secretSet: true }}
      onAuthChange={onAuthChange}
    />
  );

  expect(lastCall(onAuthChange)).toEqual({ type: 'hmac', header: 'X-Custom-Signature' });

  fireEvent.change(screen.getByLabelText('Signature Header (optional)'), { target: { value: '' } });
  expect(lastCall(onAuthChange)).toEqual({ type: 'hmac', header: '' });
});
