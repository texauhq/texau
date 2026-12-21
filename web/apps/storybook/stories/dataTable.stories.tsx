import { AGDataGrid } from '@repo/design-system/components/ui/AGDataGrid';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import { Input } from '@repo/design-system/components/ui/input';
import type { Meta, StoryObj } from '@storybook/react';
import type { ColDef, ICellRendererParams } from 'ag-grid-community';
import {
    ArrowLeft,
    Check,
    ChevronDown,
    Code2,
    Columns3,
    Dataflow,
    Filter,
    Grid3x3,
    MoreVertical,
    Plus,
    Power,
    Search,
    Settings,
    Table2,
    TextCursorInput,
    Wand2,
    X,
} from 'lucide-react';
import { useMemo, } from 'react';

interface ProspectRecord {
    id: string;
    serialNumber: number;
    fullName: string;
    email: string;
    website: string;
    aiIcpScore: number;
    response: string;
    outStatus: 'success' | 'failed';
}

const prospectData: ProspectRecord[] = [
    {
        id: '1',
        serialNumber: 1,
        fullName: 'Sarah Delgado',
        email: 'sarah@horizonview.com',
        website: 'horizonview.com',
        aiIcpScore: 45,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '2',
        serialNumber: 2,
        fullName: 'James Porter',
        email: 'james@mountainpeak.com',
        website: 'mountainpeak.com',
        aiIcpScore: 78,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
    {
        id: '3',
        serialNumber: 3,
        fullName: 'Mia Tan',
        email: 'mia@summitpeak.com',
        website: 'summitpeak.com',
        aiIcpScore: 32,
        response: '{"company": "PinnacleView", "domain": "pinnacleview.com", "industry": "Real Estate", "employees": 34, ...}',
        outStatus: 'success',
    },
    {
        id: '4',
        serialNumber: 4,
        fullName: 'Daniel Cruz',
        email: 'daniel@altitude.com',
        website: 'altitude.com',
        aiIcpScore: 61,
        response: '{"company": "NexusPoint", "domain": "nexuspoint.com", "industry": "IT Solutions", "hq": "Austin, TX", ...}',
        outStatus: 'failed',
    },
    {
        id: '5',
        serialNumber: 5,
        fullName: 'Olivia Reyes',
        email: 'olivia@summitview.com',
        website: 'summitview.com',
        aiIcpScore: 87,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '6',
        serialNumber: 6,
        fullName: 'Ethan Wright',
        email: 'ethan@nexushub.com',
        website: 'nexushub.com',
        aiIcpScore: 53,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
    {
        id: '7',
        serialNumber: 7,
        fullName: 'Hannah Kim',
        email: 'hannah@elevateyourgame.com',
        website: 'elevateyourgame.com',
        aiIcpScore: 29,
        response: '{"company": "PinnacleView", "domain": "pinnacleview.com", "industry": "Real Estate", "employees": 34, ...}',
        outStatus: 'success',
    },
    {
        id: '8',
        serialNumber: 8,
        fullName: 'Michael Santos',
        email: 'michael@pinnacleview.com',
        website: 'pinnacleview.com',
        aiIcpScore: 74,
        response: '{"company": "NexusPoint", "domain": "nexuspoint.com", "industry": "IT Solutions", "hq": "Austin, TX", ...}',
        outStatus: 'success',
    },
    {
        id: '9',
        serialNumber: 9,
        fullName: 'Sophia Lee',
        email: 'sophia@mountainview.com',
        website: 'mountainview.com',
        aiIcpScore: 12,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '10',
        serialNumber: 10,
        fullName: 'Rob Mendoza',
        email: 'rob@altitudeview.com',
        website: 'altitudeview.com',
        aiIcpScore: 66,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
    {
        id: '11',
        serialNumber: 11,
        fullName: 'Carla Gomez',
        email: 'carla@summitpeak.com',
        website: 'summitpeak.com',
        aiIcpScore: 90,
        response: '{"company": "NexusPoint", "domain": "nexuspoint.com", "industry": "IT Solutions", "hq": "Austin, TX", ...}',
        outStatus: 'success',
    },
    {
        id: '12',
        serialNumber: 12,
        fullName: 'Victor Chan',
        email: 'victor@elevate.com',
        website: 'elevate.com',
        aiIcpScore: 38,
        response: '{"company": "NexusPoint", "domain": "nexuspoint.com", "industry": "IT Solutions", "hq": "Austin, TX", ...}',
        outStatus: 'success',
    },
    {
        id: '13',
        serialNumber: 13,
        fullName: 'Laura Bennett',
        email: 'laura@nexuspoint.com',
        website: 'nexuspoint.com',
        aiIcpScore: 55,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '14',
        serialNumber: 14,
        fullName: "Kevin O'Neill",
        email: 'kevin@horizonview.com',
        website: 'horizonview.com',
        aiIcpScore: 82,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
    {
        id: '15',
        serialNumber: 15,
        fullName: 'Angela Wu',
        email: 'angela@pinnacleview.com',
        website: 'pinnacleview.com',
        aiIcpScore: 47,
        response: '{"company": "PinnacleView", "domain": "pinnacleview.com", "industry": "Real Estate", "employees": 34, ...}',
        outStatus: 'success',
    },
    {
        id: '16',
        serialNumber: 16,
        fullName: 'Patrick Doyle',
        email: 'patrick@mountainpeak.com',
        website: 'mountainpeak.com',
        aiIcpScore: 71,
        response: '{"company": "NexusPoint", "domain": "nexuspoint.com", "industry": "IT Solutions", "hq": "Austin, TX", ...}',
        outStatus: 'success',
    },
    {
        id: '17',
        serialNumber: 17,
        fullName: 'Grace Lim',
        email: 'grace@altitude.com',
        website: 'altitude.com',
        aiIcpScore: 24,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '18',
        serialNumber: 18,
        fullName: 'Eric Navarro',
        email: 'eric@summitview.com',
        website: 'summitview.com',
        aiIcpScore: 63,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
    {
        id: '19',
        serialNumber: 19,
        fullName: 'Natalie Brooks',
        email: 'natalie@elevate.com',
        website: 'elevate.com',
        aiIcpScore: 36,
        response: '{"company": "MountainPeak", "domain": "mountainpeak.com", "industry": "Outdoor Gear", "employees": 120, ...}',
        outStatus: 'success',
    },
    {
        id: '20',
        serialNumber: 20,
        fullName: 'Julia Park',
        email: 'julia@nexuspoint.com',
        website: 'nexuspoint.com',
        aiIcpScore: 80,
        response: '{"company": "Altitude", "domain": "altitude.com", "industry": "Marketing", "employees": 68, ...}',
        outStatus: 'success',
    },
];

const SerialNumberRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    return (
        <div className="flex items-center gap-3 px-3">
            <Checkbox
                checked={props.node?.isSelected() || false}
                onCheckedChange={(checked) => {
                    if (props.node) {
                        props.node.setSelected(!!checked);
                    }
                }}
                aria-label="Select row"
                className="border-token-hex-d0d5dd"
            />
            <span className="font-light text-token-hex-101928 text-[13px] leading-[120%]">
                {props.value}
            </span>
        </div>
    );
};

const FullNameRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center gap-1 px-1">
            <TextCursorInput className="h-4 w-4 text-token-hex-667185" />
            <span className="overflow-hidden text-ellipsis whitespace-nowrap font-light text-token-hex-101928 text-[13px] leading-[120%]">
                {data.fullName}
            </span>
        </div>
    );
};

const HunterIcon = () => (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" className="shrink-0">
        <circle cx="8" cy="8" r="8" fill="#FA5320" />
        <path
            d="M9.26519 5.86601C9.16199 5.89563 9.05879 5.89563 8.95559 5.89563C8.85239 5.89563 8.72439 5.86601 8.62119 5.83639C8.54279 5.81951 8.47639 5.74951 8.49359 5.64156C8.51079 5.56328 8.54559 5.50263 8.59959 5.45938C8.63999 5.43296 8.73759 5.43296 8.80399 5.45938C8.87039 5.48579 8.93679 5.56328 8.98519 5.64156C9.00239 5.66798 9.05079 5.72863 9.08559 5.75504C9.08559 5.78146 9.16679 5.89563 9.12519 5.89563L9.26519 5.86601ZM12.01 5.89563C11.8276 5.86601 11.6452 5.86601 11.4628 5.83639C11.1772 5.80678 10.7708 5.47542 10.5716 5.14407C10.4292 4.94121 10.3812 4.70332 10.2692 4.43139C10.1876 4.24617 10.0452 4.00008 9.80559 4.31052C9.72439 4.42469 9.60919 4.66158 9.53359 4.66158C9.47959 4.66158 9.47959 4.55661 9.45679 4.52699C9.43399 4.46635 9.41119 4.36698 9.38839 4.29869C9.36559 4.21181 9.31439 4.16856 9.26319 4.12531C9.11759 4.05702 8.97199 4.19181 8.89079 4.36698C8.86799 4.49077 8.63119 4.68998 8.51599 4.74323C8.09759 4.96632 7.13999 5.28009 7.05879 5.94088C7.15919 5.86341 8.41119 5.19421 7.72159 6.63266C7.31959 7.52821 9.43399 8.05732 9.53359 8.05732C9.68199 6.66149 11.1724 6.80309 11.5972 6.43629C11.9908 6.07709 12.0168 5.73613 11.5972 5.61235L12.01 5.89563Z"
            fill="white"
        />
    </svg>
);

const FindEmailRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center gap-1 px-1">
            <HunterIcon />
            <span className="overflow-hidden text-ellipsis whitespace-nowrap font-light text-token-hex-101928 text-[13px] leading-[120%]">
                {data.email}
            </span>
        </div>
    );
};

const GoogleSheetsIcon = () => (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
        <rect width="16" height="16" rx="2" fill="#3C448C" />
        <path
            d="M4 3H12V13H4V3Z"
            stroke="white"
            strokeWidth="1.5"
            fill="none"
        />
        <path d="M4 7H12M8 3V13" stroke="white" strokeWidth="1.5" />
    </svg>
);

const ScrapeWebsiteRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center gap-1 px-1">
            <GoogleSheetsIcon />
            <span className="overflow-hidden text-ellipsis whitespace-nowrap font-light text-token-hex-101928 text-[13px] leading-[120%]">
                {data.website}
            </span>
        </div>
    );
};

const AiIcpScoreRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center gap-1 px-1">
            <span className="font-light text-token-hex-101928 text-[13px] leading-[120%]">
                {data.aiIcpScore}%
            </span>
        </div>
    );
};

const ResponseRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center gap-1 px-1">
            <Code2 className="h-4 w-4 text-token-hex-667185" />
            <span className="overflow-hidden text-ellipsis whitespace-nowrap font-light text-token-hex-98a2b3 text-[13px] leading-[120%]">
                {data.response}
            </span>
        </div>
    );
};

const OutRenderer = (props: ICellRendererParams<ProspectRecord>) => {
    const data = props.data;
    if (!data) return null;

    return (
        <div className="flex items-center justify-center px-1">
            {data.outStatus === 'success' ? (
                <Check className="h-4 w-4 text-token-hex-0f973d" />
            ) : (
                <X className="h-4 w-4 text-token-hex-ed403d" />
            )}
        </div>
    );
};

const AddColumnRenderer = () => {
    return (
        <div className="flex h-full items-center justify-center">
            <Plus className="h-5 w-5 text-token-hex-101928" />
        </div>
    );
};

const createColumnDefs = (): ColDef<ProspectRecord>[] => [
    {
        headerName: 'Serial #',
        field: 'serialNumber',
        width: 132,
        cellRenderer: SerialNumberRenderer,
        sortable: true,
        filter: false,
        pinned: 'left',
        suppressSizeToFit: true,
        headerClass: 'border-r border-token-hex-e4e7ec',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-3 px-3">
                <div className="flex items-center gap-3">
                    <Checkbox className="border-token-hex-d0d5dd" />
                    <span className="font-normal text-token-hex-344054 text-[12px] leading-[145%] tracking-[-0.06px]">
                        Serial #
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-token-hex-98a2b3" />
            </div>
        ),
    },
    {
        headerName: 'Full Name',
        field: 'fullName',
        flex: 1,
        minWidth: 200,
        cellRenderer: FullNameRenderer,
        sortable: true,
        filter: 'agTextColumnFilter',
        headerClass: 'border-r border-[#FBE2B7]',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <TextCursorInput className="h-4 w-4 text-token-hex-523300" />
                    <span className="font-normal text-token-hex-523300 text-[12px] leading-[145%] tracking-[-0.06px]">
                        Full Name
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-[#F5B546]" />
            </div>
        ),
    },
    {
        headerName: 'Find Email',
        field: 'email',
        flex: 1,
        minWidth: 200,
        cellRenderer: FindEmailRenderer,
        sortable: true,
        filter: 'agTextColumnFilter',
        headerClass: 'border-r border-[#FCCEEE]',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <HunterIcon />
                    <span className="font-normal text-[#851651] text-[12px] leading-[145%] tracking-[-0.06px]">
                        Find Email
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-[#F670C7]" />
            </div>
        ),
    },
    {
        headerName: 'Scrape Website',
        field: 'website',
        flex: 1,
        minWidth: 200,
        cellRenderer: ScrapeWebsiteRenderer,
        sortable: true,
        filter: 'agTextColumnFilter',
        headerClass: 'border-r border-[#B6D8FF]',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <GoogleSheetsIcon />
                    <span className="font-normal text-[#012657] text-[12px] leading-[145%] tracking-[-0.06px]">
                        Scrape Website
                    </span>
                </div>
                <div className="flex items-center gap-1">
                    <svg
                        width="16"
                        height="16"
                        viewBox="0 0 16 16"
                        fill="none"
                        className="h-5 w-5"
                    >
                        <path
                            d="M2 2.66667H4.26667C6.50688 2.66667 7.62698 2.66667 8.48263 3.10265C9.23528 3.48614 9.8472 4.09806 10.2307 4.85071C10.6667 5.70636 10.6667 6.82646 10.6667 9.06667L10.6667 13.3333M10.6667 13.3333L7.33333 10M10.6667 13.3333L14 10"
                            stroke="#667185"
                            strokeWidth="1.25"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                        />
                    </svg>
                    <MoreVertical className="h-5 w-5 text-[#3D89DF]" />
                </div>
            </div>
        ),
    },
    {
        headerName: 'ai_icp_score',
        field: 'aiIcpScore',
        flex: 1,
        minWidth: 120,
        cellRenderer: AiIcpScoreRenderer,
        sortable: true,
        filter: 'agNumberColumnFilter',
        headerClass: 'border-r border-[#B5E3C4]',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <svg
                        width="16"
                        height="16"
                        viewBox="0 0 16 16"
                        fill="none"
                    >
                        <g clipPath="url(#clip0_17349_137414)">
                            <path
                                d="M8.66649 8C8.66649 8.36867 8.36782 8.66667 7.99982 8.66667H6.91516L6.30849 13.1167C6.08449 14.7607 4.66515 16 3.00582 16H2.66715C2.29915 16 2.00049 15.702 2.00049 15.3333C2.00049 14.9647 2.29915 14.6667 2.66715 14.6667H3.00582C4.00115 14.6667 4.85315 13.9233 4.98782 12.9367L5.57049 8.66667H4.66782C4.29982 8.66667 4.00115 8.36867 4.00115 8C4.00115 7.63133 4.29982 7.33333 4.66782 7.33333H5.75249L6.35915 2.88333C6.58315 1.23933 8.00249 0 9.66182 0H10.0005C10.3685 0 10.6672 0.298 10.6672 0.666667C10.6672 1.03533 10.3685 1.33333 10.0005 1.33333H9.66182C8.66649 1.33333 7.81449 2.07667 7.67982 3.06333L7.09716 7.33333H7.99982C8.36782 7.33333 8.66649 7.63133 8.66649 8ZM12.1525 13L13.5425 11.054C13.7565 10.7547 13.6872 10.338 13.3872 10.124C13.0872 9.90933 12.6712 9.97867 12.4572 10.2787L11.3332 11.852L10.2092 10.2787C9.99515 9.97867 9.57782 9.90867 9.27915 10.124C8.97915 10.3373 8.90982 10.754 9.12382 11.054L10.5138 13L9.12382 14.946C8.90982 15.2453 8.97915 15.662 9.27915 15.876C9.39649 15.96 9.53182 16.0007 9.66582 16.0007C9.87382 16.0007 10.0792 15.9033 10.2092 15.7213L11.3332 14.148L12.4572 15.7213C12.5872 15.9033 12.7925 16.0007 13.0005 16.0007C13.1345 16.0007 13.2698 15.96 13.3872 15.876C13.6872 15.6627 13.7565 15.246 13.5425 14.946L12.1525 13Z"
                                fill="#004617"
                            />
                        </g>
                        <defs>
                            <clipPath id="clip0_17349_137414">
                                <rect width="16" height="16" fill="white" />
                            </clipPath>
                        </defs>
                    </svg>
                    <span className="font-normal text-[#004617] text-[12px] leading-[145%] tracking-[-0.06px]">
                        ai_icp_score
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-[#5FC381]" />
            </div>
        ),
    },
    {
        headerName: 'Response',
        field: 'response',
        flex: 1,
        minWidth: 200,
        cellRenderer: ResponseRenderer,
        sortable: false,
        filter: false,
        headerClass: 'border-r border-token-hex-d0d5dd',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <Code2 className="h-4 w-4 text-token-hex-101928" />
                    <span className="font-normal text-token-hex-101928 text-[12px] leading-[145%] tracking-[-0.06px]">
                        Response
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-token-hex-98a2b3" />
            </div>
        ),
    },
    {
        headerName: 'Out',
        field: 'outStatus',
        width: 120,
        cellRenderer: OutRenderer,
        sortable: false,
        filter: false,
        suppressSizeToFit: true,
        headerClass: 'border-r border-[#EBE9FE] border-l border-token-hex-e4e7ec',
        cellClass: 'border-r border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-between gap-1 px-1">
                <div className="flex items-center gap-1">
                    <svg
                        width="20"
                        height="20"
                        viewBox="0 0 20 20"
                        fill="none"
                    >
                        <path
                            d="M5.83333 16.6667V3.33333M5.83333 3.33333L2.5 6.66666M5.83333 3.33333L9.16667 6.66666M14.1667 16.6667V7.49999M14.1667 7.49999L10.8333 10.8333M14.1667 7.49999L17.5 10.8333"
                            stroke="#3E1C96"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                        />
                    </svg>
                    <span className="font-normal text-[#3E1C96] text-[12px] leading-[145%] tracking-[-0.06px]">
                        Out
                    </span>
                </div>
                <MoreVertical className="h-5 w-5 text-[#9B8AFB]" />
            </div>
        ),
    },
    {
        headerName: '',
        width: 34,
        cellRenderer: AddColumnRenderer,
        sortable: false,
        filter: false,
        suppressSizeToFit: true,
        pinned: 'right',
        headerClass: 'border-l border-token-hex-e4e7ec',
        cellClass: 'border-l border-token-hex-e4e7ec',
        headerComponent: () => (
            <div className="flex h-full items-center justify-center">
                <Plus className="h-5 w-5 text-token-hex-101928" />
            </div>
        ),
    },
];

const CompanyLogo = () => (
    <svg width="25" height="25" viewBox="0 0 25 25" fill="none">
        <g clipPath="url(#clip0_18250_17276)">
            <path
                d="M24.3023 13.0393L19.7724 10.4424V14.2705L20.9761 14.9608L20.9827 18.9665L17.505 20.9744L16.4329 20.3604L14.59 19.3034L12.3542 18.0207L11.7183 17.6556L10.5114 16.9637L7.63797 15.3159L4.31177 17.2375L7.18515 18.8852L7.64463 19.1491L9.02805 19.9423L10.0569 20.533L10.5163 20.7968L12.3592 21.8522L12.9303 22.1807L14.7732 23.2361L17.51 24.8059L24.3156 20.8781L24.3023 13.0393Z"
                fill="#27A3F1"
            />
            <path
                d="M7.93261 20.2476L6.81056 20.8914L3.3312 18.8852L3.33619 14.8795L4.40663 14.2656L6.24953 13.2069L8.48531 11.9242L9.12125 11.5591L10.3282 10.8655L13.1999 9.21612L13.2033 5.38464L10.3315 7.03405L9.87206 7.29789L8.4903 8.09107L7.45981 8.6818L7.00034 8.94564L5.15744 10.0043L4.58809 10.3312L2.7452 11.3899L0.00832383 12.9596L0 20.7985L6.80556 24.7245L11.2638 22.1658L7.93261 20.2476Z"
                fill="#070799"
            />
            <path
                d="M12.1577 0L5.34717 3.91942V8.97053L8.6767 7.05396V5.83599L12.1577 3.83313L15.6371 5.83599V7.06724V9.18625V11.7583V12.49V13.8773V17.1811L18.9666 19.0976V15.7938V15.2662V13.6748V12.49V11.9624V9.8417V9.18625V7.06724V3.91942L12.1577 0Z"
                fill="#0372FF"
            />
        </g>
        <defs>
            <clipPath id="clip0_18250_17276">
                <rect width="25" height="25" fill="white" />
            </clipPath>
        </defs>
    </svg>
);

const Sidebar = () => (
    <div className='flex h-full w-[60px] shrink-0 flex-col items-center justify-between border-token-hex-e4e7ec border-r bg-white py-6 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]'>
        <div className="flex flex-col items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-full">
                <img
                    src="https://api.builder.io/api/v1/image/assets/TEMP/b2491971a9d6d64d134847079b4dedaa0d69a15c?width=80"
                    alt=""
                    className="h-10 w-10 rounded-full border-[1.5px] border-white"
                />
            </div>'border-r '

            <div className="flex flex-col items-center gap-1 px-2 py-3">
                <button className="flex h-11 w-11 items-center justify-center rounded-xl p-3 hover:bg-token-hex-f0f2f5">
                    <Grid3x3 className="h-5 w-5 text-token-hex-667185" />
                </button>
                <button className="flex h-11 w-11 items-center justify-center rounded-xl p-3 hover:bg-token-hex-f0f2f5">
                    <Wand2 className="h-5 w-5 text-token-hex-667185" />
                </button>
                <button className="flex h-11 w-11 items-center justify-center rounded-xl p-3 hover:bg-token-hex-f0f2f5">
                    <Table2 className="h-5 w-5 text-token-hex-667185" />
                </button>
                <button className="flex h-11 w-11 items-center justify-center rounded-xl p-3 hover:bg-token-hex-f0f2f5">
                    <Dataflow className="h-5 w-5 text-token-hex-667185" />
                </button>
                <button className="flex h-11 w-11 items-center justify-center rounded-xl border border-token-hex-f0f2f5 bg-token-hex-f0f2f5 p-3">
                    <Power className="h-5 w-5 text-token-hex-101928" />
                </button>
            </div>
        </div>

        <div className="flex flex-col items-center gap-3 px-2">
            <button className="flex h-11 w-11 items-center justify-center rounded-xl p-3 hover:bg-token-hex-f0f2f5">
                <Settings className="h-5 w-5 text-token-hex-667185" />
            </button>
            <div className="flex h-10 w-[34px] flex-col items-center justify-center">
                <CompanyLogo />
            </div>
        </div>
    </div>
);

const Topbar = () => (
    <div className='flex h-[60px] items-center justify-between border-token-hex-e4e7ec border-b px-4'>
        <div className="flex items-center gap-2">
            <ArrowLeft className="h-5 w-5 text-token-hex-667185" />
            <div className="flex flex-col">
                <h1 className="font-semibold text-token-hex-101928 text-[18px] leading-[145%]">
                    Template Name Here
                </h1>
                <p className="font-light text-token-hex-98a2b3 text-[13px] leading-[115%]">
                    Last updated a minute ago
                </p>
            </div>
        </div>

        <div className="flex items-center gap-1">
            <Button
                variant="outline"
                size="sm"
                className="h-auto gap-0.5 rounded-lg border border-token-hex-e4e7ec bg-white px-2 py-1 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]"
            >
                <Columns3 className="h-5 w-5 text-token-hex-667185" />
                <span className="font-semibold text-token-hex-101928 text-[14px] leading-[145%]">
                    Column settings
                </span>
            </Button>
            <Button
                variant="outline"
                size="sm"
                className="h-auto gap-0.5 rounded-lg border border-token-hex-e4e7ec bg-white px-2 py-1 shadow-[0_1.5px_4px_-1px_rgba(16,25,40,0.07)]"
            >
                <span className="font-semibold text-token-hex-101928 text-[14px] leading-[145%]">
                    Actions
                </span>
                <ChevronDown className="h-5 w-5 text-token-hex-667185" />
            </Button>
        </div>
    </div>
);

const TabsSection = () => (
    <div className='flex flex-col border-token-hex-e4e7ec border-b'>
        <div className='flex items-center border-token-hex-e4e7ec border-t'>
            <div className='flex h-[33px] items-center justify-center rounded-tr-lg border-token-hex-e4e7ec border-t border-r bg-white px-4'>
                <span className="font-light text-token-hex-101928 text-[13px] leading-[120%]">
                    Prospect Details
                </span>
            </div>
            <div className="flex h-[33px] items-center justify-center px-4">
                <span className="text-token-hex-344054 text-[13px] leading-[120%]">
                    Preview
                </span>
            </div>
        </div>
        <div className='flex items-center border-token-hex-e4e7ec border-t border-b px-4 py-2'>
            <Button
                variant="ghost"
                size="sm"
                className="h-auto gap-2 px-4 py-1"
            >
                <Filter className="h-5 w-5 text-token-hex-101928" />
            </Button>
            <div className="relative flex flex-1 items-center pl-4">
                <Search className="absolute left-6 h-5 w-5 text-token-hex-667185" />
                <Input
                    placeholder="Search"
                    className="h-auto border-0 bg-transparent py-0 pl-8 font-light text-token-hex-98a2b3 text-[13px] leading-[115%] placeholder:text-token-hex-98a2b3 focus-visible:ring-0"
                />
            </div>
        </div>
    </div>
);

const meta: Meta = {
    title: 'ui/DataTable',
    parameters: {
        layout: 'fullscreen',
    },
};

export default meta;
type Story = StoryObj;

export const ProspectTemplate: Story = {
    render: () => {
        const rowData = useMemo(() => prospectData, []);
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="flex h-screen w-full bg-white">
                <Sidebar />
                <div className="flex flex-1 flex-col">
                    <Topbar />
                    <TabsSection />
                    <div className="flex-1 overflow-hidden">
                        <AGDataGrid
                            rowData={rowData}
                            columnDefs={columnDefs}
                            height="100%"
                            enableSorting={true}
                            enableRowSelection={true}
                            rowSelectionMode="multiple"
                            getRowId={(params) => params.data.id}
                            suppressCellFocus={true}
                            headerHeight={37}
                            rowHeight={37}
                        />
                    </div>
                </div>
            </div>
        );
    },
};

export const Default: Story = {
    render: () => {
        const rowData = useMemo(() => prospectData, []);
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="h-screen w-full p-4">
                <AGDataGrid
                    rowData={rowData}
                    columnDefs={columnDefs}
                    height="100%"
                    enableSorting={true}
                    enableRowSelection={true}
                    rowSelectionMode="multiple"
                    getRowId={(params) => params.data.id}
                />
            </div>
        );
    },
};

export const WithPagination: Story = {
    render: () => {
        const rowData = useMemo(() => [...prospectData, ...prospectData, ...prospectData], []);
        const columnDefs = useMemo(() => createColumnDefs(), []);

        return (
            <div className="h-screen w-full p-4">
                <AGDataGrid
                    rowData={rowData}
                    columnDefs={columnDefs}
                    height="100%"
                    enablePagination={true}
                    paginationPageSize={20}
                    paginationPageSizeSelector={[10, 20, 50]}
                    enableSorting={true}
                    enableRowSelection={true}
                    rowSelectionMode="multiple"
                    getRowId={(params) => params.data.id}
                />
            </div>
        );
    },
};
