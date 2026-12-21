import { expect, test } from 'vitest';
import { setFlashToast, takeFlashToast } from './flashToast';

test('a flash toast is read once', () => {
  expect(takeFlashToast()).toBeNull();
  setFlashToast('You joined Globex');
  expect(takeFlashToast()).toBe('You joined Globex');
  expect(takeFlashToast()).toBeNull();
});
