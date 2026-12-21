import * as React from "react";
import { Card, CardContent, CardHeader, CardTitle } from "./card";
import { Button } from "./button";
import { cn } from "../../lib/utils";
import { LucideIcon } from "lucide-react";

export interface StatsCardProps {
  title: string;
  used: number;
  total: number | string;
  remaining?: string;
  icon?: LucideIcon;
  variant?: "default" | "usage" | "metric";
  action?: {
    text: string;
    onClick: () => void;
  };
  className?: string;
}

export const StatsCard = React.forwardRef<HTMLDivElement, StatsCardProps>(
  ({ title, used, total, remaining, icon: Icon, variant = "default", action, className }, ref) => {
    const percentage = typeof total === 'number' && total > 0 ? Math.round((used / total) * 100) : 0;
    
    return (
      <Card ref={ref} className={cn("pt-1 pb-0 gap-0", className)}>
        <CardHeader className="pb-2">
          <CardTitle className="text-sm font-medium text-muted-foreground flex items-center gap-2">
            {Icon && <Icon className="h-4 w-4" />}
            {title}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="flex items-baseline gap-2">
            <span className="text-2xl font-semibold">{used.toLocaleString()}</span>
            <span className="text-sm text-muted-foreground">/ {typeof total === 'number' ? total.toLocaleString() : total}</span>
          </div>
          
          {variant === "usage" && (
            <div className="space-y-1">
              <div className="h-2 bg-secondary rounded-full overflow-hidden">
                <div 
                  className={cn(
                    "h-full transition-all rounded-full",
                    percentage > 80 ? "bg-destructive" : percentage > 60 ? "bg-warning" : "bg-primary"
                  )}
                  style={{ width: `${Math.min(percentage, 100)}%` }}
                />
              </div>
              <p className="text-xs text-muted-foreground">
                {remaining && `${remaining} remaining`}
              </p>
            </div>
          )}
          
          {action && (
            <Button
              variant="outline"
              size="sm"
              onClick={action.onClick}
              className="w-full"
            >
              {action.text}
            </Button>
          )}
        </CardContent>
      </Card>
    );
  }
);

StatsCard.displayName = "StatsCard";
