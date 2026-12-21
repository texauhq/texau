import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
    RECONNECT_NOTICE_DELAY_MS,
    ReconnectingIndicator,
} from './ReconnectingIndicator';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

beforeEach(() => {
    vi.useFakeTimers();
});

afterEach(() => {
    cleanup();
    vi.useRealTimers();
});

test('stays hidden for the first five seconds, then shows', () => {
    render(<ReconnectingIndicator state="error" />);
    act(() => {
        vi.advanceTimersByTime(RECONNECT_NOTICE_DELAY_MS - 1);
    });
    expect(screen.queryByText('Reconnecting…')).toBeNull();
    act(() => {
        vi.advanceTimersByTime(1);
    });
    expect(screen.getByText('Reconnecting…')).toBeTruthy();
});

test('never shows while connected, and hides once the stream is back', () => {
    const { rerender } = render(<ReconnectingIndicator state="connected" />);
    act(() => {
        vi.advanceTimersByTime(RECONNECT_NOTICE_DELAY_MS * 2);
    });
    expect(screen.queryByText('Reconnecting…')).toBeNull();

    rerender(<ReconnectingIndicator state="disconnected" />);
    act(() => {
        vi.advanceTimersByTime(RECONNECT_NOTICE_DELAY_MS);
    });
    expect(screen.getByText('Reconnecting…')).toBeTruthy();

    rerender(<ReconnectingIndicator state="connected" />);
    expect(screen.queryByText('Reconnecting…')).toBeNull();
});
