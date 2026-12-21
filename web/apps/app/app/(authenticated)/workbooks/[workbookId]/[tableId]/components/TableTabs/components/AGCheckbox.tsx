/**
 * AG Grid Checkbox Components
 *
 * Used for row selection in the Serial # column. One is rendered per row, so this stays a light
 * native <button role="checkbox"> (Space/Enter toggle natively) instead of the Radix DS Checkbox.
 * The visible box is 18px; the button around it is 28px so the hit area meets the accessibility floor.
 */

import type React from 'react';
import { memo, useCallback } from 'react';

export type CheckboxState = boolean | 'mixed';

interface BoxProps {
    state: CheckboxState;
    label: string;
    description?: string;
    onClick: (e: React.MouseEvent) => void;
}

const CheckboxBox = ({ state, label, description, onClick }: BoxProps) => {
    const on = state !== false;
    return (
        <button
            type="button"
            role="checkbox"
            aria-checked={state}
            aria-label={label}
            aria-description={description}
            title={description}
            tabIndex={0}
            onClick={onClick}
            className="-mx-1 flex size-7 shrink-0 cursor-pointer items-center justify-center rounded focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
        >
            <span
                className={`flex size-[18px] items-center justify-center rounded border-[1.5px] transition-all duration-150 ${
                    on ? 'border-primary bg-primary text-primary-foreground shadow-sm' : 'border-input bg-background hover:border-ring'
                }`}
            >
                {state === true && (
                    <svg width="10" height="8" viewBox="0 0 10 8" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
                        <path d="M1 4L3.5 6.5L9 1" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                )}
                {state === 'mixed' && (
                    <svg width="10" height="2" viewBox="0 0 10 2" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
                        <path d="M1 1H9" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                    </svg>
                )}
            </span>
        </button>
    );
};

interface RowCheckboxProps {
    checked: boolean;
    onChange: () => void;
    /** 1-based row number, used for the accessible label. */
    rowNumber?: number;
}

/**
 * Checkbox for individual row selection in the Serial # column cell.
 */
export const RowCheckbox = memo(({ checked, onChange, rowNumber }: RowCheckboxProps) => {
    const handleClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        onChange();
    }, [onChange]);

    return <CheckboxBox state={checked} label={rowNumber ? `Select row ${rowNumber}` : 'Select row'} onClick={handleClick} />;
});
RowCheckbox.displayName = 'RowCheckbox';

/** Visual state driven entirely by the virtual SelectionState ref — no AG Grid API needed. */
export type HeaderCheckboxState = 'all' | 'some' | 'none';

interface HeaderCheckboxProps {
    state: HeaderCheckboxState;
    onClick: () => void;
}

/**
 * Header checkbox for bulk selection.
 *
 * Receives pre-computed state ('all' | 'some' | 'none') from SerialHeader so
 * this component stays pure and never reaches into the AG Grid API directly.
 */
export const HeaderCheckbox = memo(({ state, onClick }: HeaderCheckboxProps) => {
    const handleClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        onClick();
    }, [onClick]);

    return (
        <CheckboxBox
            state={state === 'all' ? true : state === 'some' ? 'mixed' : false}
            label="Select all rows"
            description="Select all matching rows, including rows that have not loaded."
            onClick={handleClick}
        />
    );
});
HeaderCheckbox.displayName = 'HeaderCheckbox';
