import { CalendarX } from "lucide-react";
import { registerNotificationRenderer } from "../registry";
import type { NotificationItem } from "../registry";

registerNotificationRenderer("scheduled_job_failed", {
  icon: <CalendarX className="h-4 w-4 text-destructive" />,
  render: (n: NotificationItem) => (
    <div>
      <p className="font-medium text-sm">{n.title}</p>
      {n.body && <p className="text-muted-foreground text-xs mt-0.5">{n.body}</p>}
    </div>
  ),
  getHref: (n: NotificationItem) => {
    const tableID = n.details?.tableID as string | undefined;
    return tableID ? `/workbooks/open/${tableID}` : undefined;
  },
});
