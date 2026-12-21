'use client';

import { AssetIcon } from '@/components/AssetIcon';
import type { Template } from '@/services/types';
import { useTemplateApi } from '@/services/useTemplateApi';
import { Card } from '@repo/design-system/components/ui/card';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { cn } from '@repo/design-system/lib/utils';
import { Briefcase, Building2, Loader2, UserSearch } from 'lucide-react';
import { useRouter } from 'next/navigation';
import type React from 'react';
import { useCallback, useEffect, useState } from 'react';

interface FindActionCardProps {
    title: string;
    description: string;
    icon: React.ReactNode;
    iconBgColor: string;
    onClick: () => void;
    isLoading?: boolean;
    disabled?: boolean;
    actionIcon?: string | null;
}

/**
 * Find Action Card Component
 * Similar design to Quick Actions but for discovery actions
 */
const FindActionCard = ({
    title,
    description,
    icon,
    iconBgColor,
    onClick,
    isLoading = false,
    disabled = false,
    actionIcon,
}: FindActionCardProps) => {
    const renderIcon = () => {
        if (isLoading) {
            return <Loader2 className="h-5 w-5 animate-spin text-white" strokeWidth={2} />;
        }
        return (
            <AssetIcon
                src={actionIcon}
                alt={title}
                width={40}
                height={40}
                className="h-10 w-10 object-cover"
                fallback={icon}
            />
        );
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
                        'flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-lg',
                        !actionIcon && iconBgColor
                    )}
                >
                    {renderIcon()}
                </div>
                <div className="flex flex-col gap-1">
                    <h3 className='font-semibold text-foreground text-sm leading-[120%]'>
                        {title}
                    </h3>
                    <p className='line-clamp-2 font-light text-muted-foreground text-xs leading-[140%]'>
                        {description}
                    </p>
                </div>
            </div>
        </Card>
    );
};

/**
 * Skeleton loader for Find Action cards
 */
const FindActionCardSkeleton = () => (
    <Card className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4">
        <div className="flex items-start gap-3">
            <Skeleton className="h-10 w-10 shrink-0 rounded-lg" />
            <div className="flex flex-1 flex-col gap-2">
                <Skeleton className="h-4 w-3/4" />
                <Skeleton className="h-3 w-full" />
            </div>
        </div>
    </Card>
);

// Action keys for the "Find" actions we want to display
const FIND_ACTION_KEYS = {
    FIND_JOBS: 'linkedin_job_search',
    FIND_BUSINESSES: 'google_maps_search',
    FIND_PROFILES: 'linkedin_people_search',
};

// Fallback data in case API doesn't return specific actions
const FALLBACK_ACTIONS = [
    {
        key: 'find_jobs',
        title: 'Find Jobs',
        description: 'Search and discover job listings from LinkedIn',
        icon: <Briefcase className="h-5 w-5 text-white" strokeWidth={2} />,
        iconBgColor: 'bg-primary',
    },
    {
        key: 'find_businesses',
        title: 'Find Local Businesses',
        description: 'Discover businesses using Google Maps search',
        icon: <Building2 className="h-5 w-5 text-white" strokeWidth={2} />,
        iconBgColor: 'bg-destructive',
    },
    {
        key: 'find_profiles',
        title: 'Find Profiles',
        description: 'Search for people profiles on LinkedIn',
        icon: <UserSearch className="h-5 w-5 text-white" strokeWidth={2} />,
        iconBgColor: 'bg-primary',
    },
];

interface FindActionsProps {
    onActionSelect?: (template: Template | null, templateId: string) => void;
}

/**
 * Find Actions Section Component
 * Displays top 3 most used global templates
 * Fetches templates sorted by usage count from the API
 */
export const FindActions = ({ onActionSelect }: FindActionsProps) => {
    const router = useRouter();
    const { getTemplates, isAuthReady } = useTemplateApi();
    const [templates, setTemplates] = useState<Template[]>([]);
    const [isLoading, setIsLoading] = useState(true);
    const [loadingTemplate, setLoadingTemplate] = useState<string | null>(null);

    /**
     * Fetch global templates from the API on component mount
     */
    useEffect(() => {
        const fetchTemplates = async () => {
            if (!isAuthReady) {
                return;
            }

            try {
                setIsLoading(true);
                // Fetch top 3 templates sorted by usage count
                const response = await getTemplates({
                    limit: 3,
                    sortBy: 'usageCount',
                    sortOrder: 'desc',
                });

                setTemplates(response.data || []);
            } catch (_error) {
                // Error handled silently - fallback data will be used
                setTemplates([]);
            } finally {
                setIsLoading(false);
            }
        };

        fetchTemplates();
    }, [isAuthReady]);

    /**
     * Handle template card click - navigates to template or triggers callback
     */
    const handleTemplateClick = useCallback(
        (template: Template) => {
            setLoadingTemplate(template.id);
            try {
                // Trigger the callback if provided
                if (onActionSelect) {
                    onActionSelect(template, template.id);
                } else {
                    // Default behavior: navigate to template preview
                    router.push(`/globalTemplates/preview/${template.id}`);
                }
            } catch (_error) {
                // Error handled silently
            } finally {
                setLoadingTemplate(null);
            }
        },
        [onActionSelect, router]
    );

    /**
     * Get display data for a template, using fallback if needed
     */
    const getTemplateDisplayData = (template: Template | null, fallbackIndex: number) => {
        if (template) {
            return {
                title: template.templateName,
                description: template.description || FALLBACK_ACTIONS[fallbackIndex].description,
                icon: FALLBACK_ACTIONS[fallbackIndex].icon,
                iconBgColor: FALLBACK_ACTIONS[fallbackIndex].iconBgColor,
                templateIcon: template.iconUrl,
            };
        }

        const fallback = FALLBACK_ACTIONS[fallbackIndex];
        return {
            ...fallback,
            templateIcon: null,
        };
    };

    if (isLoading) {
        return (
            <div className="flex flex-col gap-3">
                <h2 className='font-semibold text-foreground text-sm leading-[100%]'>
                    Discover Data
                </h2>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                    <FindActionCardSkeleton />
                    <FindActionCardSkeleton />
                    <FindActionCardSkeleton />
                </div>
            </div>
        );
    }

    // Display up to 3 templates, using fallback if less than 3 are available
    const displayTemplates = templates.slice(0, 3);
    const templatesToShow = [
        ...displayTemplates,
        ...Array(Math.max(0, 3 - displayTemplates.length)).fill(null),
    ];

    return (
        <div className="flex flex-col gap-3">
            <h2 className='font-semibold text-foreground text-sm leading-[100%]'>
                Discover Data
            </h2>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                {templatesToShow.map((template, index) => {
                    const displayData = getTemplateDisplayData(template, index);
                    return (
                        <FindActionCard
                            key={template?.id || `fallback-${index}`}
                            title={displayData.title}
                            description={displayData.description}
                            icon={displayData.icon}
                            iconBgColor={displayData.iconBgColor}
                            actionIcon={displayData.templateIcon || null}
                            onClick={() => template && handleTemplateClick(template)}
                            isLoading={template ? loadingTemplate === template.id : false}
                            disabled={loadingTemplate !== null || !template}
                        />
                    );
                })}
            </div>
        </div>
    );
};

export default FindActions;
