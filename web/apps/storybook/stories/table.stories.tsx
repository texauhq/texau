import type { Meta, StoryObj } from '@storybook/react';
import type { ColDef, ICellRendererParams } from 'ag-grid-community';
import React, { useMemo } from 'react';
import { Badge } from '@repo/design-system/components/ui/badge';
import { AGDataGrid } from '@repo/design-system/components/ui/AGDataGrid';

interface Invoice {
  id: string;
  invoice: string;
  paymentStatus: 'Paid' | 'Pending' | 'Unpaid';
  totalAmount: string;
  paymentMethod: string;
}

const invoices: Invoice[] = [
  {
    id: '1',
    invoice: 'INV001',
    paymentStatus: 'Paid',
    totalAmount: '$250.00',
    paymentMethod: 'Credit Card',
  },
  {
    id: '2',
    invoice: 'INV002',
    paymentStatus: 'Pending',
    totalAmount: '$150.00',
    paymentMethod: 'PayPal',
  },
  {
    id: '3',
    invoice: 'INV003',
    paymentStatus: 'Unpaid',
    totalAmount: '$350.00',
    paymentMethod: 'Bank Transfer',
  },
  {
    id: '4',
    invoice: 'INV004',
    paymentStatus: 'Paid',
    totalAmount: '$450.00',
    paymentMethod: 'Credit Card',
  },
  {
    id: '5',
    invoice: 'INV005',
    paymentStatus: 'Pending',
    totalAmount: '$500.00',
    paymentMethod: 'Wire Transfer',
  },
  {
    id: '6',
    invoice: 'INV006',
    paymentStatus: 'Paid',
    totalAmount: '$325.00',
    paymentMethod: 'Check',
  },
];

// Status cell renderer
const StatusRenderer = (props: ICellRendererParams<Invoice, string>) => {
  const statusVariantMap: Record<string, 'default' | 'secondary' | 'destructive' | 'outline'> = {
    Paid: 'default',
    Pending: 'secondary',
    Unpaid: 'destructive',
  };

  const status = props.value || 'Pending';
  return (
    <Badge variant={statusVariantMap[status] || 'default'}>
      {status}
    </Badge>
  );
};

const columnDefs: ColDef<Invoice>[] = [
  {
    field: 'invoice',
    headerName: 'Invoice',
    width: 120,
    minWidth: 100,
  },
  {
    field: 'paymentStatus',
    headerName: 'Status',
    width: 120,
    minWidth: 100,
    cellRenderer: StatusRenderer,
    filter: 'agSetColumnFilter',
  },
  {
    field: 'paymentMethod',
    headerName: 'Method',
    width: 150,
    minWidth: 100,
    filter: 'agTextColumnFilter',
  },
  {
    field: 'totalAmount',
    headerName: 'Amount',
    width: 120,
    minWidth: 100,
  },
];

const meta = {
  title: 'ui/Table',
  parameters: {
    layout: 'fullscreen',
  },
} satisfies Meta;

export default meta;
type Story = StoryObj;

/**
 * Default table with sorting and filtering
 */
export const Default: Story = {
  render: () => {
    const rowData = useMemo(() => invoices, []);

    return (
      <div className="min-h-screen bg-token-slate-50 p-8">
        <div className="mx-auto max-w-6xl">
          <div className="h-[620px] rounded-2xl border bg-white shadow-sm p-4">
            <AGDataGrid
              rowData={rowData}
              columnDefs={columnDefs}
              height="100%"
              enableSorting={true}
              getRowId={(params) => params.data.id}
            />
          </div>
        </div>
      </div>
    );
  },
};

/**
 * Table with pagination
 */
export const WithPagination: Story = {
  render: () => {
    const rowData = useMemo(() => invoices, []);

    return (
      <div className="min-h-screen bg-token-slate-50 p-8">
        <div className="mx-auto max-w-6xl">
          <div className="h-[620px] rounded-2xl border bg-white shadow-sm p-4">
            <AGDataGrid
              rowData={rowData}
              columnDefs={columnDefs}
              height="100%"
              enablePagination={true}
              paginationPageSize={3}
              paginationPageSizeSelector={[3, 6]}
              enableSorting={true}
              getRowId={(params) => params.data.id}
            />
          </div>
        </div>
      </div>
    );
  },
};

/**
 * Table with row selection enabled
 */
export const WithRowSelection: Story = {
  render: () => {
    const rowData = useMemo(() => invoices, []);

    return (
      <div className="min-h-screen bg-token-slate-50 p-8">
        <div className="mx-auto max-w-6xl">
          <div className="h-[620px] rounded-2xl border bg-white shadow-sm p-4">
            <AGDataGrid
              rowData={rowData}
              columnDefs={columnDefs}
              height="100%"
              enableRowSelection={true}
              rowSelectionMode="multiple"
              enableSorting={true}
              getRowId={(params) => params.data.id}
            />
          </div>
        </div>
      </div>
    );
  },
};

/**
 * Table with floating filters for search
 */
export const WithFloatingFilters: Story = {
  render: () => {
    const rowData = useMemo(() => invoices, []);

    return (
      <div className="min-h-screen bg-token-slate-50 p-8">
        <div className="mx-auto max-w-6xl">
          <div className="h-[620px] rounded-2xl border bg-white shadow-sm p-4">
            <AGDataGrid
              rowData={rowData}
              columnDefs={columnDefs}
              height="100%"
              enableFiltering={true}
              enableFloatingFilters={true}
              enableSorting={true}
              getRowId={(params) => params.data.id}
            />
          </div>
        </div>
      </div>
    );
  },
};

/**
 * Compact table with minimal styling
 */
export const Compact: Story = {
  render: () => {
    const rowData = useMemo(() => invoices, []);
    const compactColumns: ColDef<Invoice>[] = [
      { field: 'invoice', headerName: 'Invoice', width: 100 },
      { field: 'paymentStatus', headerName: 'Status', width: 100, cellRenderer: StatusRenderer },
      { field: 'totalAmount', headerName: 'Amount', width: 120 },
    ];

    return (
      <div className="w-full p-4" style={{ height: '400px' }}>
        <AGDataGrid
          rowData={rowData}
          columnDefs={compactColumns}
          height="100%"
          enableSorting={true}
          getRowId={(params) => params.data.id}
        />
      </div>
    );
  },
};
