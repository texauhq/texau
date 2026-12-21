import { describe, expect, it } from 'vitest';
import type { NotificationItem } from '../registry';
import { applyMarkAllRead, applyMarkRead } from './notificationReducers';

const item = (id: string, readAt: string | null = null): NotificationItem => ({
  id,
  eventType: 'table_ran',
  title: `t-${id}`,
  body: `b-${id}`,
  category: 'workflow',
  createdAt: '2026-01-01T00:00:00.000Z',
  readAt,
});

describe('applyMarkRead', () => {
  it('keeps the item in the list and sets a truthy readAt on the matched unread item', () => {
    const items = [item('a'), item('b'), item('c')];
    const next = applyMarkRead(items, 'b');

    expect(next).toHaveLength(3);
    const b = next.find((i) => i.id === 'b');
    expect(b?.readAt).toBeTruthy();
  });

  it('leaves other items untouched', () => {
    const items = [item('a'), item('b')];
    const next = applyMarkRead(items, 'b');

    const a = next.find((i) => i.id === 'a');
    expect(a?.readAt).toBeNull();
    // unchanged item keeps the same reference
    expect(a).toBe(items[0]);
  });

  it("does not overwrite an already-read item's readAt", () => {
    const already = '2020-01-01T00:00:00.000Z';
    const items = [item('a', already)];
    const next = applyMarkRead(items, 'a');

    expect(next[0]?.readAt).toBe(already);
    expect(next[0]).toBe(items[0]);
  });
});

describe('applyMarkAllRead', () => {
  it('keeps every item and sets a truthy readAt on all of them', () => {
    const items = [item('a'), item('b'), item('c')];
    const next = applyMarkAllRead(items);

    expect(next).toHaveLength(3);
    for (const i of next) {
      expect(i.readAt).toBeTruthy();
    }
  });

  it('preserves the existing readAt of already-read items', () => {
    const already = '2020-01-01T00:00:00.000Z';
    const items = [item('a', already), item('b')];
    const next = applyMarkAllRead(items);

    expect(next[0]?.readAt).toBe(already);
    expect(next[1]?.readAt).toBeTruthy();
  });
});
