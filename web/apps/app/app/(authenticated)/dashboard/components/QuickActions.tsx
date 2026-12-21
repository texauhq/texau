'use client';

import { useWorkbooksApi } from '@/services/workbooksApi';
import { getWorkspaceFromStorage } from '@/utils/workspace';
import { Card } from '@repo/design-system/components/ui/card';
import { toast } from '@repo/design-system/components/ui/sonner';
import { cn } from '@repo/design-system/lib/utils';
import { Database, FileSpreadsheet, Loader2, Users } from 'lucide-react';
import { useRouter } from 'next/navigation';
import type React from 'react';
import { useCallback, useState } from 'react';

interface QuickActionCardProps {
    title: string;
    description: string;
    icon: React.ReactNode;
    iconBgColor: string;
    onClick: () => void;
    isLoading?: boolean;
    disabled?: boolean;
}

/**
 * Quick Action Card Component
 * Design based on Figma card layout with colored icon backgrounds
 */
const QuickActionCard = ({
    title,
    description,
    icon,
    iconBgColor,
    onClick,
    isLoading = false,
    disabled = false,
}: QuickActionCardProps) => {
    const renderIcon = () => {
        if (isLoading) {
            return <Loader2 className="h-5 w-5 animate-spin text-white" strokeWidth={2} />;
        }
        return icon;
    };

    return (
        <Card
            className={cn(
                'group flex cursor-pointer flex-col gap-3 rounded-xl border border-border bg-card p-4 transition-all duration-200',
                'hover:border-border hover:shadow-[0_4px_12px_-2px_rgba(16,25,40,0.08)]',
                disabled && 'cursor-not-allowed opacity-50'
            )}
            onClick={disabled ? undefined : onClick}
        >
            <div className="flex items-start gap-3">
                <div
                    className={cn(
                        'flex h-10 w-10 shrink-0 items-center justify-center rounded-lg',
                        iconBgColor
                    )}
                >
                    {renderIcon()}
                </div>
                <div className="flex flex-col gap-1">
                    <h3 className='font-semibold text-foreground text-sm leading-[120%]'>
                        {title}
                    </h3>
                    <p className='font-light text-muted-foreground text-xs leading-[140%]'>
                        {description}
                    </p>
                </div>
            </div>
        </Card>
    );
};

interface QuickActionsProps {
    onOpenCSVImport: () => void;
    onOpenCRMImport: () => void;
}

/**
 * Quick Actions Section Component
 * Contains three main actions: Create Table from Scratch, Import from CSV, Import from CRM
 */
export const QuickActions = ({
    onOpenCSVImport,
    onOpenCRMImport,
}: QuickActionsProps) => {
    const router = useRouter();
    const { createWorkbook, isAuthReady } = useWorkbooksApi();
    const [isCreating, setIsCreating] = useState(false);

    /**
     * Creates a new table from scratch and navigates to it
     */
    const handleCreateFromScratch = useCallback(async () => {
        const workspaceId = getWorkspaceFromStorage();
        if (!workspaceId || !isAuthReady) {
            return;
        }

        setIsCreating(true);
        try {
            const workbook = await createWorkbook({
                name: 'New Workbook',
                description: 'Created from dashboard quick action',
            });
            const firstTableId = workbook.tables?.[0]?.id;
            router.push(firstTableId ? `/workbooks/${workbook.id}/${firstTableId}` : `/workbooks/${workbook.id}`);
        } catch (error) {
            const message = (error as { message?: string })?.message;
            toast.error(message ?? 'Failed to create workbook. Please try again.');
        } finally {
            setIsCreating(false);
        }
    }, [createWorkbook, isAuthReady, router]);

    return (
        <div className="flex flex-col gap-3">
            <h2 className='font-semibold text-foreground text-sm leading-[100%]'>
                Quick Actions
            </h2>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                <QuickActionCard
                    title="Create Table from Scratch"
                    description="Start with a blank table and shape your data your way."
                    icon={<Database className="h-5 w-5 text-white" strokeWidth={2} />}
                    iconBgColor="bg-primary"
                    onClick={handleCreateFromScratch}
                    isLoading={isCreating}
                    disabled={isCreating}
                />
                <QuickActionCard
                    title="Import from CSV"
                    description="Upload a CSV and instantly turn it into a live table."
                    icon={<FileSpreadsheet className="h-5 w-5 text-white" strokeWidth={2} />}
                    iconBgColor="bg-success"
                    onClick={onOpenCSVImport}
                />
                <QuickActionCard
                    title="Import from CRM"
                    description="Connect your CRM and keep your data in sync, automatically."
                    icon={<Users className="h-5 w-5 text-white" strokeWidth={2} />}
                    iconBgColor="bg-primary"
                    onClick={onOpenCRMImport}
                />
            </div>
        </div>
    );
};

export default QuickActions;
