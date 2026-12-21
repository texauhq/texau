import { CreditCard } from "lucide-react";
import { registerNotificationRenderer } from "../registry";
import type { NotificationItem } from "../registry";

registerNotificationRenderer("credits_threshold", {
  icon: <CreditCard className="h-4 w-4 text-warning" />,
  render: (n: NotificationItem) => (
    <div>
      <p className="font-medium text-sm">{n.title}</p>
      {n.body && <p className="text-muted-foreground text-xs mt-0.5">{n.body}</p>}
    </div>
  ),
  getHref: () => "/settings/billing",
});
