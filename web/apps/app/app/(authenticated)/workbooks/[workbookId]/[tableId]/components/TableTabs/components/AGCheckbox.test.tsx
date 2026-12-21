import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { HeaderCheckbox, RowCheckbox } from './AGCheckbox';

describe('AGCheckbox a11y', () => {
    it('row checkbox exposes role, label and aria-checked', () => {
        const onChange = vi.fn();
        const { rerender } = render(<RowCheckbox checked={false} onChange={onChange} rowNumber={3} />);
        const box = screen.getByRole('checkbox', { name: 'Select row 3' });
        expect(box.getAttribute('aria-checked')).toBe('false');
        fireEvent.click(box);
        expect(onChange).toHaveBeenCalledTimes(1);
        rerender(<RowCheckbox checked onChange={onChange} rowNumber={3} />);
        expect(screen.getByRole('checkbox').getAttribute('aria-checked')).toBe('true');
    });

    it('header checkbox maps none/some/all to false/mixed/true', () => {
        const states = { none: 'false', some: 'mixed', all: 'true' } as const;
        for (const [state, expected] of Object.entries(states)) {
            const { unmount } = render(<HeaderCheckbox state={state as keyof typeof states} onClick={() => {}} />);
            expect(screen.getByRole('checkbox', { name: 'Select all rows' }).getAttribute('aria-checked')).toBe(expected);
            unmount();
        }
    });
});
