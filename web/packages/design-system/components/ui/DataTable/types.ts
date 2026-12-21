export interface CompanyData {
    id: string;
    domain: string;
    company: {
        name: string;
        logo: string;
        verified: boolean;
    };
    contact: {
        name: string;
        avatar: string;
        title: string;
    };
    jobOpenings: {
        count: number;
        trend: 'up' | 'down' | 'stable';
    };
    website: string;
    industry: string;
    size: string;
    location: string;
    status: 'active' | 'inactive' | 'pending';
}

export interface DataTableProps<T = any> {
    data: T[];
    columns: any[]; // TanStack Table ColumnDef
    onTypeChange?: (columnId: string, type: string) => void;
    onActionClick?: (action: string, row: T) => void;
    onFilterClick?: () => void;
    onSearch?: (value: string) => void;
    onRowSelectionChange?: (selectedRows: T[], rowSelection?: Record<string, boolean>) => void;
    rowSelection?: Record<string, boolean>; // Controlled row selection state
    handleScroll?: (scrollTop: number, scrollHeight: number, clientHeight: number) => void;
    showTabs?: boolean;
    title?: string;
    showSearch?: boolean;
    showFilter?: boolean;
    isRowLoading?: (rowId: string) => boolean;
    heightOffset?: number; // Offset in pixels for height calculation (default: 160)
    onRowClick?: (row: any) => void;
}
