import type { Meta, StoryObj } from '@storybook/react';
import { RowCheckbox, HeaderCheckbox } from '../../../apps/app/app/(authenticated)/tables/[tableId]/components/TableTabs/components/AGCheckbox';
import { useState } from 'react';

const meta = {
  title: 'AG Grid/AGCheckbox',
  component: RowCheckbox,
  tags: ['autodocs'],
  parameters: {
    layout: 'centered',
    docs: {
      description: {
        component: 'Custom checkbox components for AG Grid row selection. Follows Figma specs: 18x18px, rounded 4px, with proper hover and selected states.',
      },
    },
  },
} satisfies Meta<typeof RowCheckbox>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * Unchecked row checkbox in default state
 */
export const RowCheckboxUnchecked: Story = {
  render: () => {
    const [checked, setChecked] = useState(false);
    return (
      <RowCheckbox
        checked={checked}
        onChange={() => setChecked(!checked)}
      />
    );
  },
};

/**
 * Checked row checkbox in selected state
 */
export const RowCheckboxChecked: Story = {
  render: () => {
    const [checked, setChecked] = useState(true);
    return (
      <RowCheckbox
        checked={checked}
        onChange={() => setChecked(!checked)}
      />
    );
  },
};

/**
 * Interactive row checkbox that toggles between states
 */
export const RowCheckboxInteractive: Story = {
  render: () => {
    const [checked, setChecked] = useState(false);
    return (
      <div className="flex flex-col gap-4">
        <RowCheckbox
          checked={checked}
          onChange={() => setChecked(!checked)}
        />
        <p className="text-sm text-muted-foreground">
          Current state: {checked ? 'Checked' : 'Unchecked'}
        </p>
      </div>
    );
  },
};

/**
 * Header checkbox in unselected state (no rows selected)
 */
export const HeaderCheckboxNone: Story = {
  render: () => {
    // Mock AG Grid API with no selected rows
    const mockApi = {
      getDisplayedRowCount: () => 10,
      getSelectedRows: () => [],
      deselectAll: () => console.log('Deselect all'),
      selectAll: () => console.log('Select all'),
    } as any;

    return <HeaderCheckbox api={mockApi} />;
  },
};

/**
 * Header checkbox in selected state (all rows selected)
 */
export const HeaderCheckboxAll: Story = {
  render: () => {
    // Mock AG Grid API with all rows selected
    const mockApi = {
      getDisplayedRowCount: () => 10,
      getSelectedRows: () => new Array(10).fill({}),
      deselectAll: () => console.log('Deselect all'),
      selectAll: () => console.log('Select all'),
    } as any;

    return <HeaderCheckbox api={mockApi} />;
  },
};

/**
 * Header checkbox in indeterminate state (some rows selected)
 */
export const HeaderCheckboxIndeterminate: Story = {
  render: () => {
    // Mock AG Grid API with some rows selected
    const mockApi = {
      getDisplayedRowCount: () => 10,
      getSelectedRows: () => new Array(5).fill({}),
      deselectAll: () => console.log('Deselect all'),
      selectAll: () => console.log('Select all'),
    } as any;

    return <HeaderCheckbox api={mockApi} />;
  },
};

/**
 * Multiple row checkboxes in a table-like layout
 */
export const MultipleRowCheckboxes: Story = {
  render: () => {
    const [selectedRows, setSelectedRows] = useState<number[]>([]);

    const toggleRow = (index: number) => {
      setSelectedRows(prev =>
        prev.includes(index)
          ? prev.filter(i => i !== index)
          : [...prev, index]
      );
    };

    return (
      <div className="flex flex-col gap-2 border rounded p-4">
        <div className="font-medium text-sm mb-2">Table Rows</div>
        {[0, 1, 2, 3, 4].map((index) => (
          <div key={index} className="flex items-center gap-3 py-1">
            <RowCheckbox
              checked={selectedRows.includes(index)}
              onChange={() => toggleRow(index)}
            />
            <span className="text-sm">Row {index + 1}</span>
          </div>
        ))}
        <div className="text-xs text-muted-foreground mt-2">
          Selected: {selectedRows.length} of 5
        </div>
      </div>
    );
  },
};

/**
 * Design specifications validation display
 */
export const DesignSpecs: Story = {
  render: () => (
    <div className="flex flex-col gap-6 p-4">
      <div>
        <h3 className="font-semibold mb-2">Figma Design Specs</h3>
        <ul className="text-sm space-y-1 text-muted-foreground">
          <li>• Size: 18x18px</li>
          <li>• Border radius: 4px (rounded)</li>
          <li>• Selected color: #3B82F6 (Blue/500)</li>
          <li>• Unselected border: #D0D5DD (Grey/300)</li>
          <li>• Hover border: #9CA3AF (Grey/400)</li>
          <li>• Transition: 150ms duration</li>
        </ul>
      </div>
      <div className="flex gap-4 items-center">
        <div className="text-center">
          <RowCheckbox checked={false} onChange={() => {}} />
          <p className="text-xs mt-2">Unchecked</p>
        </div>
        <div className="text-center">
          <RowCheckbox checked={true} onChange={() => {}} />
          <p className="text-xs mt-2">Checked</p>
        </div>
      </div>
    </div>
  ),
};
