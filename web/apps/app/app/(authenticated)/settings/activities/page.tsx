'use client';

import { showBacklog } from '@/lib/backlog';
import { useV3 } from '@/providers/V3Provider';
import { notFound } from 'next/navigation';

import { DataTable } from '@repo/design-system/components/ui/DataTable';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@repo/design-system/components/ui/select';
import type { ColumnDef } from '@tanstack/react-table';
import { FilterIcon } from 'lucide-react';
import { useMemo, useState } from 'react';

/**
 * Display interface for activities in the table
 */
interface ActivityDisplay {
    id: string;
    user: string;
    userAvatar: string;
    type: string;
    tableName: string;
    description: string;
    timestamp: string;
    rawTimestamp: string;
}

/**
 * Format timestamp to relative time
 */
const formatTimeAgo = (dateString: string): string => {
    const date = new Date(dateString);
    const now = new Date();
    const diffInMs = now.getTime() - date.getTime();
    const diffInSeconds = Math.floor(diffInMs / 1000);
    const diffInMinutes = Math.floor(diffInSeconds / 60);
    const diffInHours = Math.floor(diffInMinutes / 60);
    const diffInDays = Math.floor(diffInHours / 24);

    if (diffInDays > 7) {
        return date.toLocaleDateString('en-US', {
            month: 'short',
            day: 'numeric',
            year: date.getFullYear() !== now.getFullYear() ? 'numeric' : undefined,
        });
    }
    if (diffInDays > 0) {
        return `${diffInDays} day${diffInDays > 1 ? 's' : ''} ago`;
    }
    if (diffInHours > 0) {
        return `${diffInHours} hour${diffInHours > 1 ? 's' : ''} ago`;
    }
    if (diffInMinutes > 0) {
        return `${diffInMinutes} minute${diffInMinutes > 1 ? 's' : ''} ago`;
    }
    return 'Just now';
};

// Mock activity data for development
const MOCK_ACTIVITIES: ActivityDisplay[] = [
    {
        id: '1',
        user: 'John Smith',
        userAvatar: 'JS',
        type: 'Integration',
        tableName: 'Integrations',
        description: 'Connected Hubspot CRM',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 5).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 5).toISOString(),
    },
    {
        id: '2',
        user: 'Sarah Johnson',
        userAvatar: 'SJ',
        type: 'Member',
        tableName: 'Members',
        description: 'Invited new member',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 30).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 30).toISOString(),
    },
    {
        id: '3',
        user: 'Mike Wilson',
        userAvatar: 'MW',
        type: 'Table',
        tableName: 'Leads Table',
        description: 'Created new table',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 2).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 2).toISOString(),
    },
    {
        id: '4',
        user: 'Emily Davis',
        userAvatar: 'ED',
        type: 'Webhook',
        tableName: 'Webhooks',
        description: 'Created incoming webhook',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 5).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 5).toISOString(),
    },
    {
        id: '5',
        user: 'John Smith',
        userAvatar: 'JS',
        type: 'Schedule',
        tableName: 'Schedules',
        description: 'Updated schedule interval',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24).toISOString(),
    },
    {
        id: '6',
        user: 'Sarah Johnson',
        userAvatar: 'SJ',
        type: 'Template',
        tableName: 'Templates',
        description: 'Used Global Template',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24 * 2).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24 * 2).toISOString(),
    },
    {
        id: '7',
        user: 'Mike Wilson',
        userAvatar: 'MW',
        type: 'Integration',
        tableName: 'Integrations',
        description: 'Disconnected Salesforce',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24 * 3).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24 * 3).toISOString(),
    },
    {
        id: '8',
        user: 'Emily Davis',
        userAvatar: 'ED',
        type: 'Member',
        tableName: 'Members',
        description: 'Changed member role to Admin',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24 * 4).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24 * 4).toISOString(),
    },
    {
        id: '9',
        user: 'John Smith',
        userAvatar: 'JS',
        type: 'Table',
        tableName: 'Contacts Table',
        description: 'Added 150 rows via import',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24 * 5).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24 * 5).toISOString(),
    },
    {
        id: '10',
        user: 'Sarah Johnson',
        userAvatar: 'SJ',
        type: 'Workspace',
        tableName: 'Workspace',
        description: 'Updated workspace settings',
        timestamp: formatTimeAgo(new Date(Date.now() - 1000 * 60 * 60 * 24 * 7).toISOString()),
        rawTimestamp: new Date(Date.now() - 1000 * 60 * 60 * 24 * 7).toISOString(),
    },
];

function ActivitiesPage() {
    // Filters
    const [userFilter, setUserFilter] = useState<string>('all');
    const [typeFilter, setTypeFilter] = useState<string>('all');

    // Use mock data
    const activities = MOCK_ACTIVITIES;

    // Get unique users for filter dropdown
    const uniqueUsers = useMemo(() => {
        const users = new Set(activities.map(item => item.user));
        return Array.from(users).sort();
    }, [activities]);

    // Get unique types for filter dropdown
    const uniqueTypes = useMemo(() => {
        const types = new Set(activities.map(item => item.type));
        return Array.from(types).sort();
    }, [activities]);

    // Filter activities based on selected filters
    const filteredActivities = useMemo(() => {
        return activities.filter(activity => {
            const matchesUser = userFilter === 'all' || activity.user === userFilter;
            const matchesType = typeFilter === 'all' || activity.type === typeFilter;
            return matchesUser && matchesType;
        });
    }, [activities, userFilter, typeFilter]);

    const columns: ColumnDef<ActivityDisplay>[] = useMemo(
        () => [
            {
                id: 'select',
                header: ({ table }) => (
                    <Checkbox
                        checked={table.getIsAllPageRowsSelected()}
                        onCheckedChange={(value) => table.toggleAllPageRowsSelected(!!value)}
                        aria-label="Select all"
                    />
                ),
                cell: ({ row }) => (
                    <Checkbox
                        checked={row.getIsSelected()}
                        onCheckedChange={(value) => row.toggleSelected(!!value)}
                        aria-label="Select row"
                    />
                ),
                enableSorting: false,
                enableHiding: false,
                size: 50,
                minSize: 50,
                maxSize: 50,
            },
            {
                accessorKey: 'user',
                header: () => (
                    <div className='font-normal text-foreground text-xs leading-[145%]'>
                        User
                    </div>
                ),
                cell: ({ row }) => (
                    <div className="flex items-center gap-2">
                        <div className='flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-primary/10 font-semibold text-foreground text-xs'>
                            {row.original.userAvatar || row.original.user.charAt(0).toUpperCase()}
                        </div>
                        <span className='font-light text-foreground text-xs leading-[120%]'>
                            {row.original.user}
                        </span>
                    </div>
                ),
                size: 180,
            },
            {
                accessorKey: 'type',
                header: () => (
                    <div className='font-normal text-foreground text-xs leading-[145%]'>
                        Type
                    </div>
                ),
                cell: ({ row }) => (
                    <Badge
                        variant="outline"
                        className="border-muted bg-muted text-foreground"
                    >
                        {row.original.type}
                    </Badge>
                ),
                size: 120,
            },
            {
                accessorKey: 'tableName',
                header: () => (
                    <div className='font-normal text-foreground text-xs leading-[145%]'>
                        Table name
                    </div>
                ),
                cell: ({ row }) => (
                    <div className='font-light text-foreground text-xs leading-[120%]'>
                        {row.original.tableName}
                    </div>
                ),
                size: 160,
            },
            {
                accessorKey: 'description',
                header: () => (
                    <div className='font-normal text-foreground text-xs leading-[145%]'>
                        Description
                    </div>
                ),
                cell: ({ row }) => (
                    <div className='font-light text-foreground text-xs leading-[120%]'>
                        {row.original.description}
                    </div>
                ),
                size: 250,
            },
            {
                accessorKey: 'timestamp',
                header: () => (
                    <div className='font-normal text-foreground text-xs leading-[145%]'>
                        Timestamp
                    </div>
                ),
                cell: ({ row }) => (
                    <div
                        className='font-light text-muted-foreground text-xs leading-[120%]'
                        title={new Date(row.original.rawTimestamp).toLocaleString()}
                    >
                        {row.original.timestamp}
                    </div>
                ),
                size: 150,
            },
        ],
        []
    );

    return (
        <div className="space-y-4">
            <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                    {/* User Filter */}
                    <Select
                        value={userFilter}
                        onValueChange={setUserFilter}
                    >
                        <SelectTrigger className="h-9 w-[160px]">
                            <FilterIcon className="mr-2 h-4 w-4" />
                            <SelectValue placeholder="All Users" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="all">All Users</SelectItem>
                            {uniqueUsers.map(user => (
                                <SelectItem key={user} value={user}>{user}</SelectItem>
                            ))}
                        </SelectContent>
                    </Select>

                    {/* Type Filter */}
                    <Select
                        value={typeFilter}
                        onValueChange={setTypeFilter}
                    >
                        <SelectTrigger className="h-9 w-[140px]">
                            <FilterIcon className="mr-2 h-4 w-4" />
                            <SelectValue placeholder="All Types" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="all">All Types</SelectItem>
                            {uniqueTypes.map(type => (
                                <SelectItem key={type} value={type}>{type}</SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                </div>

            </div>

            <DataTable
                columns={columns}
                data={filteredActivities}
            />
        </div>
    );
}

export default function ActivitiesSettingsPage() {
    const v3 = useV3();
    if (!v3 || !showBacklog) {
        notFound();
    }
    return <ActivitiesPage />;
}
