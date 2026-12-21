import React from 'react';
import { Card, CardContent } from '@repo/design-system/components/ui/card';
import { LucideIcon } from 'lucide-react';

interface StatsOverviewCardProps {
    title: string;
    value: string;
    icon: LucideIcon;
    subtext?: string;
    className?: string;
}

export const StatsOverviewCard = React.memo<StatsOverviewCardProps>(({
    title,
    value,
    icon: Icon,
    subtext,
    className = '',
}) => {
    return (
        <Card className={className}>
            <CardContent>
                <div className="flex items-center justify-between">
                    <div>
                        <p className="text-sm text-muted-foreground">{title}</p>
                        <p className="text-2xl font-semibold">{value}</p>
                        {subtext && <p className="text-xs text-muted-foreground mt-1">{subtext}</p>}
                    </div>
                    <Icon className="h-8 w-8 text-muted-foreground" />
                </div>
            </CardContent>
        </Card>
    );
});

StatsOverviewCard.displayName = 'StatsOverviewCard';
