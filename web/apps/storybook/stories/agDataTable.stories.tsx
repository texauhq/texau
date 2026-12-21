import { AGDataGrid, type CellRendererProps, type ColDef } from '@repo/design-system/components/ui/AGDataGrid';
import { Avatar, AvatarFallback, AvatarImage } from '@repo/design-system/components/ui/avatar';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@repo/design-system/components/ui/dropdown-menu';
import type { Meta, StoryObj } from '@storybook/react';
import { Bot, Building, Globe, Loader2, Mail, MoreHorizontal } from 'lucide-react';
import React, { useState, useCallback, useMemo } from 'react';

// Mock data types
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

// Generate mock data
export const mockData: CompanyData[] = Array.from({ length: 50 }, (_, index) => ({
    id: `company-${index + 1}`,
    domain: `company${index + 1}.com`,
    company: {
        name: `Company ${index + 1}`,
        logo: `https://api.dicebear.com/7.x/initials/svg?seed=Company${index + 1}`,
        verified: Math.random() > 0.5,
    },
    contact: {
        name: `Contact ${index + 1}`,
        avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=Contact${index + 1}`,
        title: `Manager ${index + 1}`,
    },
    jobOpenings: {
        count: Math.floor(Math.random() * 50) + 1,
        trend: ['up', 'down', 'stable'][Math.floor(Math.random() * 3)] as 'up' | 'down' | 'stable',
    },
    website: `https://company${index + 1}.com`,
    industry: ['Technology', 'Healthcare', 'Finance', 'Education', 'Retail'][Math.floor(Math.random() * 5)],
    size: ['1-10', '11-50', '51-200', '201-500', '500+'][Math.floor(Math.random() * 5)],
    location: ['New York', 'San Francisco', 'London', 'Tokyo', 'Berlin'][Math.floor(Math.random() * 5)],
    status: ['active', 'inactive', 'pending'][Math.floor(Math.random() * 3)] as 'active' | 'inactive' | 'pending',
}));

// Mock API function for pagination
const mockFetchPaginatedData = async (page: number, pageSize = 20): Promise<{
    data: CompanyData[];
    hasMore: boolean;
    totalPages: number;
}> => {
    await new Promise(resolve => setTimeout(resolve, 1000));

    const startIndex = (page - 1) * pageSize;
    const endIndex = startIndex + pageSize;
    const totalItems = 1000;
    const totalPages = Math.ceil(totalItems / pageSize);

    const paginatedData = Array.from({ length: pageSize }, (_, index) => {
        const itemIndex = startIndex + index;
        if (itemIndex >= totalItems) return null;

        return {
            id: `company-${itemIndex + 1}`,
            domain: `company${itemIndex + 1}.com`,
            company: {
                name: `Company ${itemIndex + 1}`,
                logo: `https://api.dicebear.com/7.x/initials/svg?seed=Company${itemIndex + 1}`,
                verified: Math.random() > 0.5,
            },
            contact: {
                name: `Contact ${itemIndex + 1}`,
                avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=Contact${itemIndex + 1}`,
                title: `Manager ${itemIndex + 1}`,
            },
            jobOpenings: {
                count: Math.floor(Math.random() * 50) + 1,
                trend: ['up', 'down', 'stable'][Math.floor(Math.random() * 3)] as 'up' | 'down' | 'stable',
            },
            website: `https://company${itemIndex + 1}.com`,
            industry: ['Technology', 'Healthcare', 'Finance', 'Education', 'Retail'][Math.floor(Math.random() * 5)],
            size: ['1-10', '11-50', '51-200', '201-500', '500+'][Math.floor(Math.random() * 5)],
            location: ['New York', 'San Francisco', 'London', 'Tokyo', 'Berlin'][Math.floor(Math.random() * 5)],
            status: ['active', 'inactive', 'pending'][Math.floor(Math.random() * 3)] as 'active' | 'inactive' | 'pending',
        };
    }).filter(Boolean) as CompanyData[];

    return {
        data: paginatedData,
        hasMore: page < totalPages,
        totalPages,
    };
};

// Custom cell renderers
const DomainCellRenderer = (props: CellRendererProps<CompanyData, string>) => (
    <div className='cursor-pointer font-mono text-primary text-sm hover:underline'>
        {props.value}
    </div>
);

const CompanyCellRenderer = (props: CellRendererProps<CompanyData>) => {
    const company = props.data?.company;
    if (!company) return null;

    return (
        <div className="flex items-center gap-3">
            <Avatar className="h-6 w-6">
                <AvatarImage src={company.logo} alt={company.name} />
                <AvatarFallback className="text-xs">{company.name.charAt(0)}</AvatarFallback>
            </Avatar>
            <div className="flex items-center gap-1.5">
                <span className='font-medium text-sm'>{company.name}</span>
                {company.verified && (
                    <div className='h-1.5 w-1.5 rounded-full bg-primary' title="Verified" />
                )}
            </div>
        </div>
    );
};

const ContactCellRenderer = (props: CellRendererProps<CompanyData>) => {
    const contact = props.data?.contact;
    if (!contact) return null;

    return (
        <div className="flex items-center gap-3">
            <Avatar className="h-6 w-6">
                <AvatarImage src={contact.avatar} alt={contact.name} />
                <AvatarFallback className="text-xs">{contact.name.charAt(0)}</AvatarFallback>
            </Avatar>
            <div className="flex flex-col">
                <span className='font-medium text-sm'>{contact.name}</span>
                <span className='text-muted-foreground text-xs'>{contact.title}</span>
            </div>
        </div>
    );
};

const JobOpeningsCellRenderer = (props: CellRendererProps<CompanyData>) => {
    const jobOpenings = props.data?.jobOpenings;
    if (!jobOpenings) return null;

    const trendColor = jobOpenings.trend === 'up' ? 'text-token-green-600' :
        jobOpenings.trend === 'down' ? 'text-token-red-600' : 'text-token-gray-600';

    return (
        <div className="flex items-center gap-2">
            <span className='font-medium text-sm'>{jobOpenings.count}</span>
            <span className={`text-xs ${trendColor}`}>
                {jobOpenings.trend === 'up' ? '↗' : jobOpenings.trend === 'down' ? '↘' : '→'}
            </span>
        </div>
    );
};

const IndustryCellRenderer = (props: CellRendererProps<CompanyData, string>) => (
    <Badge variant="secondary" className="text-xs">
        {props.value}
    </Badge>
);

const StatusCellRenderer = (props: CellRendererProps<CompanyData, string>) => {
    const status = props.value;
    const statusConfig = {
        active: { color: 'bg-token-green-100 text-token-green-800', label: 'Active' },
        pending: { color: 'bg-token-yellow-100 text-token-yellow-800', label: 'Pending' },
        inactive: { color: 'bg-token-red-100 text-token-red-800', label: 'Inactive' },
    };
    const config = statusConfig[status as keyof typeof statusConfig] || statusConfig.active;

    return (
        <Badge className={`text-xs ${config.color}`}>
            {config.label}
        </Badge>
    );
};

const ActionsCellRenderer = (props: CellRendererProps<CompanyData>) => {
    const handleAction = (action: string) => {
        console.log('Action clicked:', action, props.data);
    };

    return (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm" className="h-8 w-8 p-0">
                    <MoreHorizontal className="h-4 w-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
                <DropdownMenuItem onClick={() => handleAction('view')}>
                    <Building className="mr-2 h-4 w-4" />
                    View Company
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => handleAction('website')}>
                    <Globe className="mr-2 h-4 w-4" />
                    Visit Website
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => handleAction('contact')}>
                    <Mail className="mr-2 h-4 w-4" />
                    Contact
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => handleAction('ai')}>
                    <Bot className="mr-2 h-4 w-4" />
                    AI Analysis
                </DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
};

// Column definitions
const createColumnDefs = (): ColDef<CompanyData>[] => [
    {
        field: 'id',
        headerName: 'Serial #',
        width: 120,
        checkboxSelection: true,
        headerCheckboxSelection: true,
        pinned: 'left',
    },
    {
        field: 'domain',
        headerName: 'Domain',
        width: 180,
        cellRenderer: DomainCellRenderer,
        filter: 'agTextColumnFilter',
    },
    {
        field: 'company.name',
        headerName: 'Company',
        width: 220,
        cellRenderer: CompanyCellRenderer,
        filter: 'agTextColumnFilter',
    },
    {
        field: 'contact.name',
        headerName: 'Contact',
        width: 220,
        cellRenderer: ContactCellRenderer,
        filter: 'agTextColumnFilter',
    },
    {
        field: 'jobOpenings.count',
        headerName: 'Jobs',
        width: 120,
        cellRenderer: JobOpeningsCellRenderer,
        filter: 'agNumberColumnFilter',
    },
    {
        field: 'industry',
        headerName: 'Industry',
        width: 160,
        cellRenderer: IndustryCellRenderer,
        filter: 'agSetColumnFilter',
    },
    {
        field: 'size',
        headerName: 'Size',
        width: 120,
        filter: 'agSetColumnFilter',
    },
    {
        field: 'location',
        headerName: 'Location',
        width: 160,
        filter: 'agTextColumnFilter',
    },
    {
        field: 'status',
        headerName: 'Status',
        width: 120,
        cellRenderer: StatusCellRenderer,
        filter: 'agSetColumnFilter',
    },
    {
        field: 'actions',
        headerName: '',
        width: 80,
        cellRenderer: ActionsCellRenderer,
        sortable: false,
        filter: false,
        pinned: 'right',
    },
];

const meta: Meta<typeof AGDataGrid> = {
    title: 'ui/AGDataGrid',
    component: AGDataGrid,
    parameters: {
        layout: 'fullscreen',
    },
};

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
    render: () => {
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="p-4">
                <AGDataGrid
                    rowData={mockData}
                    columnDefs={columnDefs}
                    height="calc(100vh - 100px)"
                    enableRowSelection
                    rowSelectionMode="multiple"
                    enableSorting
                    enableFiltering
                    enableFloatingFilters
                    onRowSelectionChanged={(rows) => console.log('Selected rows:', rows)}
                />
            </div>
        );
    },
};

export const WithPagination: Story = {
    render: () => {
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="p-4">
                <AGDataGrid
                    rowData={mockData}
                    columnDefs={columnDefs}
                    height="calc(100vh - 100px)"
                    enableRowSelection
                    enablePagination
                    paginationPageSize={10}
                    paginationPageSizeSelector={[10, 25, 50]}
                    enableSorting
                    enableFiltering
                    enableFloatingFilters
                />
            </div>
        );
    },
};

export const WithInfiniteScroll: Story = {
    render: () => {
        const [data, setData] = useState<CompanyData[]>([]);
        const [currentPage, setCurrentPage] = useState(1);
        const [loading, setLoading] = useState(false);
        const [totalPages, setTotalPages] = useState(0);

        const columnDefs = useMemo(() => createColumnDefs(), []);

        // Load initial data
        React.useEffect(() => {
            const loadInitialData = async () => {
                setLoading(true);
                try {
                    const result = await mockFetchPaginatedData(1);
                    setData(result.data);
                    setTotalPages(result.totalPages);
                    setCurrentPage(1);
                } catch (error) {
                    console.error('Failed to load initial data:', error);
                } finally {
                    setLoading(false);
                }
            };

            loadInitialData();
        }, []);

        // Handle infinite scroll
        const handleScrollEnd = useCallback(async () => {
            if (loading || currentPage >= totalPages) return;

            setLoading(true);
            try {
                const nextPage = currentPage + 1;
                const result = await mockFetchPaginatedData(nextPage);
                setData(prevData => [...prevData, ...result.data]);
                setCurrentPage(nextPage);
            } catch (error) {
                console.error('Failed to load next page:', error);
            } finally {
                setLoading(false);
            }
        }, [currentPage, totalPages, loading]);

        return (
            <div className="p-4">
                <div className='mb-4 rounded-lg bg-muted/20 p-4'>
                    <div className="flex items-center justify-between">
                        <div>
                            <h3 className='font-semibold text-lg'>Infinite Scroll with AG Grid</h3>
                            <p className='text-muted-foreground text-sm'>
                                Scroll down to load more data automatically
                            </p>
                        </div>
                        <div className="text-right">
                            <div className='text-muted-foreground text-sm'>
                                Page: {currentPage} of {totalPages}
                            </div>
                            <div className='text-muted-foreground text-sm'>
                                Items loaded: {data.length}
                            </div>
                            {loading && (
                                <div className='mt-2 flex items-center gap-2 text-primary text-sm'>
                                    <Loader2 className="h-4 w-4 animate-spin" />
                                    Loading...
                                </div>
                            )}
                        </div>
                    </div>
                </div>

                <AGDataGrid
                    rowData={data}
                    columnDefs={columnDefs}
                    height="calc(100vh - 200px)"
                    enableRowSelection
                    enableSorting
                    enableFiltering
                    enableInfiniteScroll
                    onScrollEnd={handleScrollEnd}
                    loading={loading}
                />
            </div>
        );
    },
};

export const Minimal: Story = {
    render: () => {
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="p-4">
                <AGDataGrid
                    rowData={mockData.slice(0, 20)}
                    columnDefs={columnDefs}
                    height="500px"
                    enableSorting={false}
                    enableFiltering={false}
                />
            </div>
        );
    },
};

export const DarkTheme: Story = {
    render: () => {
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className='min-h-screen bg-token-slate-900 p-4'>
                <AGDataGrid
                    rowData={mockData}
                    columnDefs={columnDefs}
                    height="calc(100vh - 100px)"
                    themeClass="quartz-dark"
                    enableRowSelection
                    enablePagination
                    paginationPageSize={10}
                    enableSorting
                    enableFiltering
                    enableFloatingFilters
                />
            </div>
        );
    },
};

/**
 * Selection Persistence with Infinite Scroll
 * 
 * Demonstrates how "Select All" persists when loading new rows.
 * When Select All is active and new rows are loaded via infinite scroll,
 * the new rows are automatically selected.
 */
export const SelectionPersistence: Story = {
    render: () => {
        const [data, setData] = useState<CompanyData[]>([]);
        const [currentPage, setCurrentPage] = useState(1);
        const [loading, setLoading] = useState(false);
        const [totalPages, setTotalPages] = useState(0);
        const [isSelectAllActive, setIsSelectAllActive] = useState(false);
        const [selectedCount, setSelectedCount] = useState(0);

        const columnDefs = useMemo(() => createColumnDefs(), []);

        // Load initial data
        React.useEffect(() => {
            const loadInitialData = async () => {
                setLoading(true);
                try {
                    const result = await mockFetchPaginatedData(1, 150);
                    setData(result.data);
                    setTotalPages(result.totalPages);
                    setCurrentPage(1);
                } catch (error) {
                    console.error('Failed to load initial data:', error);
                } finally {
                    setLoading(false);
                }
            };

            loadInitialData();
        }, []);

        // Handle infinite scroll
        const handleScrollEnd = useCallback(async () => {
            if (loading || currentPage >= totalPages) return;

            setLoading(true);
            try {
                const nextPage = currentPage + 1;
                const result = await mockFetchPaginatedData(nextPage, 150);
                setData(prevData => [...prevData, ...result.data]);
                setCurrentPage(nextPage);
            } catch (error) {
                console.error('Failed to load next page:', error);
            } finally {
                setLoading(false);
            }
        }, [currentPage, totalPages, loading]);

        // Track selection changes
        const handleSelectionChanged = useCallback((selectedRows: CompanyData[]) => {
            setSelectedCount(selectedRows.length);

            // Check if all rows are selected (Select All was triggered)
            const allSelected = data.length > 0 && selectedRows.length === data.length;
            if (allSelected && !isSelectAllActive) {
                setIsSelectAllActive(true);
            } else if (selectedRows.length === 0 && isSelectAllActive) {
                setIsSelectAllActive(false);
            }
        }, [data.length, isSelectAllActive]);

        return (
            <div className="p-4">
                <div className='mb-4 rounded-lg bg-muted/20 p-4'>
                    <div className="flex items-center justify-between">
                        <div>
                            <h3 className='font-semibold text-lg'>Selection Persistence Demo</h3>
                            <p className='text-muted-foreground text-sm'>
                                Click "Select All" then scroll down - new rows will be auto-selected
                            </p>
                        </div>
                        <div className="text-right">
                            <div className='text-muted-foreground text-sm'>
                                Page: {currentPage} of {totalPages} | Items: {data.length}
                            </div>
                            <div className='font-medium text-primary text-sm'>
                                Selected: {selectedCount} | Select All: {isSelectAllActive ? 'Active' : 'Inactive'}
                            </div>
                            {loading && (
                                <div className='mt-2 flex items-center gap-2 text-primary text-sm'>
                                    <Loader2 className="h-4 w-4 animate-spin" />
                                    Loading more...
                                </div>
                            )}
                        </div>
                    </div>
                </div>

                <AGDataGrid
                    rowData={data}
                    columnDefs={columnDefs}
                    height="calc(100vh - 200px)"
                    enableRowSelection
                    rowSelectionMode="multiple"
                    enableSorting
                    enableFiltering
                    enableInfiniteScroll
                    onScrollEnd={handleScrollEnd}
                    onRowSelectionChanged={handleSelectionChanged}
                    loading={loading}
                    paginationPageSize={150}
                />
            </div>
        );
    },
};
