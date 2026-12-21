import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { FieldTypeDropdown } from '@repo/design-system/components/ui/DataTable/FieldTypeDropdown';

const props = { type: 'text', onTypeChange: () => {}, fieldTypes: [] as never[] };

describe('FieldTypeDropdown trigger label', () => {
    it('defaults to Column options', () => {
        render(<FieldTypeDropdown {...props} />);
        expect(screen.getByRole('button', { name: 'Column options' })).toBeTruthy();
    });
    it('accepts a triggerLabel override', () => {
        render(<FieldTypeDropdown {...props} triggerLabel="Add column" />);
        expect(screen.getByRole('button', { name: 'Add column' })).toBeTruthy();
    });
});
