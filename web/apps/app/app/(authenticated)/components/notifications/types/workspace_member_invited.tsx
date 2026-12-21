import { Users } from "lucide-react";
import { INVITATION_OPEN_EVENT } from "../events";
import { registerNotificationRenderer } from "../registry";
import type { NotificationItem } from "../registry";

registerNotificationRenderer("workspace_member_invited", {
  icon: <Users className="h-4 w-4 text-primary" />,
  render: (n: NotificationItem) => (
    <div>
      <p className="font-medium text-sm">{n.title}</p>
      {n.body && <p className="text-muted-foreground text-xs mt-0.5">{n.body}</p>}
    </div>
  ),
  onClick: () => {
    if (typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent(INVITATION_OPEN_EVENT));
    }
    return true;
  },
});
