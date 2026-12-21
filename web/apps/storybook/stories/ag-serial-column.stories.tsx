import type { Meta, StoryObj } from '@storybook/react';
// NOTE: These imports reference the main app's AG Grid components/types.
// This story documents app-specific table behavior and is not part of the shared design system.
import { SerialHeader, SerialCell } from '../../../apps/app/app/(authenticated)/tables/[tableId]/components/TableTabs/components/AGSerialColumn';
import type { TableRowData } from '../../../apps/app/services/types';
import { useState } from 'react';

const meta = {
  title: 'AG Grid/AGSerialColumn',
  component: SerialCell,
  tags: ['autodocs'],
  parameters: {
    layout: 'padded',
    docs: {
      description: {
        component: 'Serial number column components for AG Grid. First pinned column with checkbox and play button. Fixed width: 132px.',
      },
    },
  },
} satisfies Meta<typeof SerialCell>;

export default meta;
type Story = StoryObj<typeof meta>;

// Mock AG Grid API
const createMockApi = (selectedCount: number, totalCount: number) => ({
  getDisplayedRowCount: () => totalCount,
  getSelectedRows: () => new Array(selectedCount).fill({}),
  deselectAll: () => console.log('Deselect all'),
  selectAll: () => console.log('Select all'),
  refreshHeader: () => console.log('Refresh header'),
  refreshCells: () => console.log('Refresh cells'),
} as any);

// Mock node
const createMockNode = (rowIndex: number, isSelected: boolean) => ({
  rowIndex,
  isSelected: () => isSelected,
  setSelected: (selected: boolean) => console.log(`Set row ${rowIndex} selected:`, selected),
} as any);

/**
 * Serial header with no rows selected
 */
export const HeaderNoSelection: Story = {
  render: () => (
    <div style={{ height: '34px', width: '132px' }}>
      <SerialHeader api={createMockApi(0, 10)} />
    </div>
  ),
};

/**
 * Serial header with all rows selected
 */
export const HeaderAllSelected: Story = {
  render: () => (
    <div style={{ height: '34px', width: '132px' }}>
      <SerialHeader api={createMockApi(10, 10)} />
    </div>
  ),
};

/**
 * Serial header with some rows selected (indeterminate)
 */
export const HeaderIndeterminate: Story = {
  render: () => (
    <div style={{ height: '34px', width: '132px' }}>
      <SerialHeader api={createMockApi(5, 10)} />
    </div>
  ),
};

/**
 * Serial cell unselected without processor columns
 */
export const CellUnselectedNoProcessor: Story = {
  args: {
    node: createMockNode(0, false),
    api: createMockApi(0, 10),
    data: { id: '1' } as TableRowData,
    hasProcessorColumns: false,
    onRunRow: (rowId: string) => console.log('Run row:', rowId),
  },
};

/**
 * Serial cell selected without processor columns
 */
export const CellSelectedNoProcessor: Story = {
  args: {
    node: createMockNode(0, true),
    api: createMockApi(1, 10),
    data: { id: '1' } as TableRowData,
    hasProcessorColumns: false,
    onRunRow: (rowId: string) => console.log('Run row:', rowId),
  },
};

/**
 * Serial cell unselected with processor columns (shows play button on hover)
 */
export const CellUnselectedWithProcessor: Story = {
  args: {
    node: createMockNode(0, false),
    api: createMockApi(0, 10),
    data: { id: '1' } as TableRowData,
    hasProcessorColumns: true,
    onRunRow: (rowId: string) => console.log('Run row:', rowId),
  },
};

/**
 * Serial cell selected with processor columns
 */
export const CellSelectedWithProcessor: Story = {
  args: {
    node: createMockNode(0, true),
    api: createMockApi(1, 10),
    data: { id: '1' } as TableRowData,
    hasProcessorColumns: true,
    onRunRow: (rowId: string) => console.log('Run row:', rowId),
  },
};

/**
 * Multiple serial cells in table layout
 */
export const MultipleRows: Story = {
  render: () => {
    const [selectedRows, setSelectedRows] = useState<number[]>([]);

    const createInteractiveNode = (index: number) => ({
      rowIndex: index,
      isSelected: () => selectedRows.includes(index),
      setSelected: (selected: boolean) => {
        setSelectedRows(prev =>
          selected
            ? [...prev, index]
            : prev.filter(i => i !== index)
        );
      },
    } as any);

    return (
      <div className="flex flex-col border rounded overflow-hidden" style={{ width: '132px' }}>
        <div style={{ height: '34px', borderBottom: '1px solid #E4E7EC' }}>
          <SerialHeader api={createMockApi(selectedRows.length, 5)} />
        </div>
        {[0, 1, 2, 3, 4].map((index) => (
          <div
            key={index}
            style={{ height: '37px', borderBottom: index < 4 ? '1px solid #E5E7EB' : 'none' }}
          >
            <SerialCell
              node={createInteractiveNode(index)}
              api={createMockApi(selectedRows.length, 5)}
              data={{ id: `row-${index}` } as TableRowData}
              hasProcessorColumns={true}
              onRunRow={(rowId) => console.log('Run row:', rowId)}
            />
          </div>
        ))}
      </div>
    );
  },
};

/**
 * Design specifications display
 */
export const DesignSpecs: Story = {
  render: () => (
    <div className="flex flex-col gap-6 p-4">
      <div>
        <h3 className="font-semibold mb-2">Figma Design Specs</h3>
        <ul className="text-sm space-y-1 text-muted-foreground">
          <li>• Column width: 132px (fixed, pinned left)</li>
          <li>• Header height: 34px</li>
          <li>• Cell height: 37px (36px + 1px border)</li>
          <li>• Contains: Checkbox + Serial number + Play button (hover)</li>
          <li>• Checkbox: 18x18px</li>
          <li>• Play button: Shows on row hover when processor columns present</li>
          <li>• Font: PP Mori, 13px, light weight</li>
        </ul>
      </div>
      <div className="flex gap-4">
        <div>
          <div className="text-sm font-medium mb-2">Header</div>
          <div style={{ height: '34px', width: '132px', border: '1px solid #E4E7EC' }}>
            <SerialHeader api={createMockApi(0, 10)} />
          </div>
        </div>
        <div>
          <div className="text-sm font-medium mb-2">Cell (with processor)</div>
          <div style={{ height: '37px', width: '132px', border: '1px solid #E4E7EC' }}>
            <SerialCell
              node={createMockNode(0, false)}
              api={createMockApi(0, 10)}
              data={{ id: '1' } as TableRowData}
              hasProcessorColumns={true}
              onRunRow={(rowId) => console.log('Run row:', rowId)}
            />
          </div>
        </div>
      </div>
    </div>
  ),
};

/**
 * Serial column behavior demonstration
 */
export const InteractiveBehavior: Story = {
  render: () => {
    const [selectedRows, setSelectedRows] = useState<number[]>([]);

    const createInteractiveNode = (index: number) => ({
      rowIndex: index,
      isSelected: () => selectedRows.includes(index),
      setSelected: (selected: boolean) => {
        setSelectedRows(prev =>
          selected
            ? [...prev, index]
            : prev.filter(i => i !== index)
        );
      },
    } as any);

    return (
      <div className="flex flex-col gap-4">
        <div className="text-sm">
          <strong>Instructions:</strong> Click checkboxes to select rows. Hover over cells to see play button (when processor columns are present).
        </div>
        <div className="flex flex-col border rounded overflow-hidden" style={{ width: '132px' }}>
          <div style={{ height: '34px', borderBottom: '1px solid #E4E7EC' }}>
            <SerialHeader api={createMockApi(selectedRows.length, 5)} />
          </div>
          {[0, 1, 2, 3, 4].map((index) => (
            <div
              key={index}
              style={{ height: '37px', borderBottom: index < 4 ? '1px solid #E5E7EB' : 'none' }}
            >
              <SerialCell
                node={createInteractiveNode(index)}
                api={createMockApi(selectedRows.length, 5)}
                data={{ id: `row-${index}` } as TableRowData}
                hasProcessorColumns={true}
                onRunRow={(rowId) => alert(`Run row: ${rowId}`)}
              />
            </div>
          ))}
        </div>
        <div className="text-sm text-muted-foreground">
          Selected: {selectedRows.length} of 5 rows
        </div>
      </div>
    );
  },
};
