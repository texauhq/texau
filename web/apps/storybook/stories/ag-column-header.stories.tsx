import type { Meta, StoryObj } from '@storybook/react';
import { AGColumnHeader, getColumnColors } from '../../../apps/app/app/(authenticated)/tables/[tableId]/components/TableTabs/components/AGColumnHeader';
import type { TableColumn } from '../../../apps/app/services/types';

const meta = {
  title: 'AG Grid/AGColumnHeader',
  component: AGColumnHeader,
  tags: ['autodocs'],
  parameters: {
    layout: 'padded',
    docs: {
      description: {
        component: 'Custom column header component for AG Grid. Displays column icons, names, and type-specific color schemes. Follows Figma design specs: 34px height, 12px font, proper spacing.',
      },
    },
  },
} satisfies Meta<typeof AGColumnHeader>;

export default meta;
type Story = StoryObj<typeof meta>;

// Mock field types for dropdown
const mockFieldTypes = [
  { value: 'text', label: 'Text', icon: null },
  { value: 'number', label: 'Number', icon: null },
  { value: 'date', label: 'Date', icon: null },
  { value: 'url', label: 'URL', icon: null },
];

const mockHandlers = {
  onTypeChange: (type: string) => console.log('Type changed:', type),
  onModalOpen: (type: string, data?: unknown) => console.log('Modal opened:', type, data),
};

/**
 * Processor column type with blue color scheme
 */
export const ProcessorColumn: Story = {
  args: {
    column: {
      id: 'col1',
      name: 'enrichment_column',
      displayName: 'Email Finder',
      type: 'text',
      columnType: 'processor',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Datasource column type with pink color scheme
 */
export const DatasourceColumn: Story = {
  args: {
    column: {
      id: 'col2',
      name: 'linkedin_url',
      displayName: 'LinkedIn URL',
      type: 'url',
      columnType: 'datasource',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Static column type with yellow color scheme
 */
export const StaticColumn: Story = {
  args: {
    column: {
      id: 'col3',
      name: 'company_name',
      displayName: 'Company Name',
      type: 'text',
      columnType: 'static',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Out column type with purple color scheme
 */
export const OutColumn: Story = {
  args: {
    column: {
      id: 'col4',
      name: 'result_email',
      displayName: 'Result Email',
      type: 'text',
      columnType: 'out',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Response data column type with gray color scheme
 */
export const ResponseDataColumn: Story = {
  args: {
    column: {
      id: 'col5',
      name: 'api_response',
      displayName: 'API Response',
      type: 'text',
      columnType: 'response_data',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Derived column type with green color scheme
 */
export const DerivedColumn: Story = {
  args: {
    column: {
      id: 'col6',
      name: 'calculated_field',
      displayName: 'Calculated Score',
      type: 'number',
      columnType: 'derived',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Default column type with neutral color scheme
 */
export const DefaultColumn: Story = {
  args: {
    column: {
      id: 'col7',
      name: 'custom_field',
      displayName: 'Custom Field',
      type: 'text',
      columnType: undefined,
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * Column with long display name that gets truncated
 */
export const LongNameColumn: Story = {
  args: {
    column: {
      id: 'col8',
      name: 'very_long_column_name',
      displayName: 'This Is A Very Long Column Display Name That Should Truncate',
      type: 'text',
      columnType: 'processor',
    } as TableColumn,
    fieldTypes: mockFieldTypes,
    ...mockHandlers,
  },
};

/**
 * All column types displayed together for comparison
 */
export const AllColumnTypes: Story = {
  render: () => {
    const columns: Array<{ column: TableColumn; label: string }> = [
      {
        column: { id: 'c1', name: 'processor', displayName: 'Processor', type: 'text', columnType: 'processor' } as TableColumn,
        label: 'Processor (Blue)',
      },
      {
        column: { id: 'c2', name: 'datasource', displayName: 'Datasource', type: 'text', columnType: 'datasource' } as TableColumn,
        label: 'Datasource (Pink)',
      },
      {
        column: { id: 'c3', name: 'static', displayName: 'Static', type: 'text', columnType: 'static' } as TableColumn,
        label: 'Static (Yellow)',
      },
      {
        column: { id: 'c4', name: 'out', displayName: 'Out', type: 'text', columnType: 'out' } as TableColumn,
        label: 'Out (Purple)',
      },
      {
        column: { id: 'c5', name: 'response_data', displayName: 'Response Data', type: 'text', columnType: 'response_data' } as TableColumn,
        label: 'Response Data (Gray)',
      },
      {
        column: { id: 'c6', name: 'derived', displayName: 'Derived', type: 'text', columnType: 'derived' } as TableColumn,
        label: 'Derived (Green)',
      },
      {
        column: { id: 'c7', name: 'default', displayName: 'Default', type: 'text', columnType: undefined } as TableColumn,
        label: 'Default (Neutral)',
      },
    ];

    return (
      <div className="flex flex-col gap-4">
        {columns.map(({ column, label }) => (
          <div key={column.id} className="flex flex-col gap-2">
            <div className="text-sm font-medium">{label}</div>
            <div style={{ width: '250px', height: '34px' }}>
              <AGColumnHeader
                column={column}
                fieldTypes={mockFieldTypes}
                {...mockHandlers}
              />
            </div>
          </div>
        ))}
      </div>
    );
  },
};

/**
 * Color scheme reference guide
 */
export const ColorSchemeReference: Story = {
  render: () => {
    const columns: TableColumn[] = [
      { id: 'c1', name: 'processor', displayName: 'Processor', type: 'text', columnType: 'processor' } as TableColumn,
      { id: 'c2', name: 'datasource', displayName: 'Datasource', type: 'text', columnType: 'datasource' } as TableColumn,
      { id: 'c3', name: 'static', displayName: 'Static', type: 'text', columnType: 'static' } as TableColumn,
      { id: 'c4', name: 'out', displayName: 'Out', type: 'text', columnType: 'out' } as TableColumn,
      { id: 'c5', name: 'response_data', displayName: 'Response Data', type: 'text', columnType: 'response_data' } as TableColumn,
      { id: 'c6', name: 'derived', displayName: 'Derived', type: 'text', columnType: 'derived' } as TableColumn,
    ];

    return (
      <div className="flex flex-col gap-6 p-4">
        <h3 className="font-semibold text-lg">Column Type Color Schemes</h3>
        {columns.map((column) => {
          const colors = getColumnColors(column);
          return (
            <div key={column.id} className="flex flex-col gap-2 border-b pb-4">
              <div className="font-medium">{column.columnType}</div>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <span className="text-muted-foreground">Header BG:</span> {colors.headerBg}
                </div>
                <div>
                  <span className="text-muted-foreground">Border:</span> {colors.headerBorder}
                </div>
                <div>
                  <span className="text-muted-foreground">Text:</span> {colors.textColor}
                </div>
                <div>
                  <span className="text-muted-foreground">Dots:</span> {colors.dotsColor}
                </div>
              </div>
              <div style={{ width: '200px', height: '34px' }}>
                <AGColumnHeader
                  column={column}
                  fieldTypes={mockFieldTypes}
                  {...mockHandlers}
                />
              </div>
            </div>
          );
        })}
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
          <li>• Header height: 34px</li>
          <li>• Font size: 12px</li>
          <li>• Font weight: 400 (normal)</li>
          <li>• Font family: PP Mori, Inter, sans-serif</li>
          <li>• Icon size: 16x16px</li>
          <li>• Padding: 16px horizontal, 7px vertical</li>
          <li>• Letter spacing: -0.06px</li>
          <li>• Line height: 1.45</li>
        </ul>
      </div>
      <div style={{ width: '300px', height: '34px' }}>
        <AGColumnHeader
          column={{
            id: 'spec',
            name: 'example_column',
            displayName: 'Example Column',
            type: 'text',
            columnType: 'processor',
          } as TableColumn}
          fieldTypes={mockFieldTypes}
          {...mockHandlers}
        />
      </div>
    </div>
  ),
};
