import React from 'react';
import { Activity } from '../data/mockData';

interface ActivityItemProps {
    activity: Activity;
}

export const ActivityItem = React.memo<ActivityItemProps>(({ activity }) => {
    return (
        <div className="flex items-center gap-4">
            {/* Avatar */}
            <div className={`w-8 h-8 rounded-full ${activity.avatarColor} flex items-center justify-center text-white text-sm font-medium flex-shrink-0`}>
                {activity.avatar}
            </div>

            {/* Description */}
            <div className="flex-1 text-foreground">
                {activity.description}
            </div>

            {/* Time */}
            <div className="text-sm text-muted-foreground flex-shrink-0">
                {activity.time}
            </div>
        </div>
    );
});

ActivityItem.displayName = 'ActivityItem';
