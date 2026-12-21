import React from 'react';
import {
    Card,
    CardContent,
    CardFooter,
    CardHeader,
    CardTitle
} from '@repo/design-system/components/ui/card';
import { cn } from '@repo/design-system/lib/utils';

export interface StatsCardProps {
    title: string;
    used: string | number;
    total?: string;
    remaining?: string;
    action?: {
        text: string;
        onClick: () => void;
    };
    className?: string;
}

export const StatsCard: React.FC<StatsCardProps> = ({
    title,
    used,
    total,
    remaining,
    action,
    className
}) => {
    return (
        <Card className={cn("", className)}>
            {/* Main Section - White Background */}
            <CardHeader className="flex flex-row items-center justify-between space-y-0 px-4 py-1">
                <CardTitle className="text-sm font-light text-foreground mb-1 ">
                    {title}
                </CardTitle>
            </CardHeader>
            <CardContent className="px-4 mb-1">
                <div className="flex items-center gap-1 ">
                    <div className="text-2xl ">{used || 0}</div>
                    {total && (
                        <p className="text-xs text-muted-foreground mt-1">
                            /{total}
                        </p>
                    )}
                </div>
            </CardContent>

            {/* Footer Section - Light Beige/Gold Background */}
            {remaining && action && (
                <CardFooter className="bg-muted px-4 py-2 flex items-center justify-between rounded-b-xl shadow-none">
                    <span className="text-sm text-warning font-light">
                        {remaining} {title} left
                    </span>
                    <button
                        onClick={action.onClick}
                        className="text-sm text-warning font-bold underline-offset-4 hover:underline"
                    >
                        {action.text}
                    </button>
                </CardFooter>
            )}
        </Card>
    );
};