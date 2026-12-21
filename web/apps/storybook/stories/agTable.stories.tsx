import { AGDataGrid, type ColDef } from '@repo/design-system/components/ui/AGDataGrid';
import type { Meta, StoryObj } from '@storybook/react';
import { useMemo } from 'react';

interface Invoice {
    invoice: string;
    paymentStatus: string;
    totalAmount: string;
    paymentMethod: string;
}

const invoices: Invoice[] = [
    {
        invoice: 'INV001',
        paymentStatus: 'Paid',
        totalAmount: '$250.00',
        paymentMethod: 'Credit Card',
    },
    {
        invoice: 'INV002',
        paymentStatus: 'Pending',
        totalAmount: '$150.00',
        paymentMethod: 'PayPal',
    },
    {
        invoice: 'INV003',
        paymentStatus: 'Unpaid',
        totalAmount: '$350.00',
        paymentMethod: 'Bank Transfer',
    },
    {
        invoice: 'INV004',
        paymentStatus: 'Paid',
        totalAmount: '$450.00',
        paymentMethod: 'Credit Card',
    },
    {
        invoice: 'INV005',
        paymentStatus: 'Paid',
        totalAmount: '$550.00',
        paymentMethod: 'PayPal',
    },
    {
        invoice: 'INV006',
        paymentStatus: 'Pending',
        totalAmount: '$200.00',
        paymentMethod: 'Bank Transfer',
    },
    {
        invoice: 'INV007',
        paymentStatus: 'Unpaid',
        totalAmount: '$300.00',
        paymentMethod: 'Credit Card',
    },
];

/**
 * Powerful data grids built using AG Grid - the industry standard for React data grids.
 * Provides enterprise-grade features like sorting, filtering, pagination, row selection, and more.
 */
const meta: Meta<typeof AGDataGrid> = {
    title: 'ui/AGTable',
    component: AGDataGrid,
    tags: ['autodocs'],
    parameters: {
        docs: {
            description: {
                component: 'A simple AG Grid table displaying invoice data with sorting and filtering capabilities.',
            },
        },
    },
    args: {
        rowData: invoices,
    },
}; export default meta;

type Story = StoryObj<typeof meta>;

/**
 * The default form of the AG Grid table.
 * Features automatic sorting and a clean, modern design.
 */
export const Default: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 150,
                filter: 'agTextColumnFilter',
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
                filter: 'agTextColumnFilter',
            },
            {
                field: 'paymentMethod',
                headerName: 'Method',
                filter: 'agTextColumnFilter',
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 150,
                filter: 'agTextColumnFilter',
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <div className='mb-2 text-muted-foreground text-sm'>
                    A list of your recent invoices.
                </div>
                <AGDataGrid<Invoice>
                    rowData={invoices}
                    columnDefs={columnDefs}
                    height="400px"
                    enableSorting
                    enableFiltering
                />
            </div>
        );
    },
};

/**
 * AG Grid table with pagination enabled.
 * Allows users to navigate through large datasets efficiently.
 */
export const WithPagination: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 150,
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
            },
            {
                field: 'paymentMethod',
                headerName: 'Method',
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 150,
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <div className='mb-2 text-muted-foreground text-sm'>
                    A list of your recent invoices with pagination.
                </div>
                <AGDataGrid<Invoice>
                    rowData={invoices}
                    columnDefs={columnDefs}
                    height="400px"
                    enablePagination
                    paginationPageSize={5}
                    paginationPageSizeSelector={[5, 10, 20]}
                    enableSorting
                    enableFiltering
                />
            </div>
        );
    },
};

/**
 * AG Grid table with row selection enabled.
 * Allows users to select multiple rows with checkboxes.
 */
export const WithRowSelection: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 150,
                checkboxSelection: true,
                headerCheckboxSelection: true,
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
            },
            {
                field: 'paymentMethod',
                headerName: 'Method',
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 150,
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <div className='mb-2 text-muted-foreground text-sm'>
                    Select invoices to perform bulk actions.
                </div>
                <AGDataGrid<Invoice>
                    rowData={invoices}
                    columnDefs={columnDefs}
                    height="400px"
                    enableRowSelection
                    rowSelectionMode="multiple"
                    enableSorting
                    onRowSelectionChanged={(rows) => console.log('Selected:', rows)}
                />
            </div>
        );
    },
};

/**
 * AG Grid table with floating filters.
 * Provides inline filtering directly in column headers.
 */
export const WithFloatingFilters: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 150,
                filter: 'agTextColumnFilter',
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
                filter: 'agSetColumnFilter',
            },
            {
                field: 'paymentMethod',
                headerName: 'Method',
                filter: 'agSetColumnFilter',
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 150,
                filter: 'agTextColumnFilter',
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <div className='mb-2 text-muted-foreground text-sm'>
                    Filter data directly in column headers.
                </div>
                <AGDataGrid<Invoice>
                    rowData={invoices}
                    columnDefs={columnDefs}
                    height="400px"
                    enableSorting
                    enableFiltering
                    enableFloatingFilters
                />
            </div>
        );
    },
};

/**
 * Compact AG Grid table without pagination.
 * Optimized for displaying small datasets.
 */
export const Compact: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 120,
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
                width: 120,
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 120,
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <AGDataGrid<Invoice>
                    rowData={invoices.slice(0, 4)}
                    columnDefs={columnDefs}
                    height="300px"
                    enableSorting
                />
            </div>
        );
    },
};
/**
 * AG Grid table with TexAu custom theme.
 * Demonstrates the custom styling with colored column headers matching Figma design.
 * Uses the .ag-texau-theme CSS class defined in the design system.
 */
export const TexAuTheme: Story = {
    render: () => {
        const columnDefs = useMemo<ColDef<Invoice>[]>(() => [
            {
                field: 'invoice',
                headerName: 'Invoice',
                width: 150,
            },
            {
                field: 'paymentStatus',
                headerName: 'Status',
                width: 150,
            },
            {
                field: 'paymentMethod',
                headerName: 'Method',
                width: 150,
            },
            {
                field: 'totalAmount',
                headerName: 'Amount',
                width: 150,
                cellClass: 'text-right',
            },
        ], []);

        return (
            <div className="p-4">
                <div className='mb-2 text-muted-foreground text-sm'>
                    TexAu custom theme with Figma-accurate styling. Uses the ag-texau-theme CSS class.
                </div>
                <div className="ag-texau-theme" style={{ height: '400px' }}>
                    <AGDataGrid<Invoice>
                        rowData={invoices}
                        columnDefs={columnDefs}
                        height="100%"
                        enableSorting
                        enableRowSelection
                        rowHeight={37}
                        headerHeight={34}
                    />
                </div>
            </div>
        );
    },
};