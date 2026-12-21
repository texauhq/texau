import { Users } from "lucide-react";
import { registerNotificationRenderer } from "../registry";
import type { NotificationItem } from "../registry";

registerNotificationRenderer("workspace_member_joined", {
  icon: <Users className="h-4 w-4 text-primary" />,
  render: (n: NotificationItem) => (
    <div>
      <p className="font-medium text-sm">{n.title}</p>
      {n.body && <p className="text-muted-foreground text-xs mt-0.5">{n.body}</p>}
    </div>
  ),
  getHref: () => "/settings/members",
});
