import * as React from "react";
import { Badge } from "./ui/badge";
import { cn } from "../lib/utils";
import {
  CheckCircle,
  Clock,
  XCircle,
  AlertCircle,
  Loader2,
  Play,
  Pause
} from "lucide-react";

type StatusType =
  | "running"
  | "completed"
  | "idle"
  | "error"
  | "warning"
  | "processing"
  | "paused";

interface StatusBadgeProps {
  status: StatusType;
  text?: string;
  animate?: boolean;
  className?: string;
}

const statusConfig = {
  running: { icon: Play, variant: "running", defaultText: "Running" },
  completed: { icon: CheckCircle, variant: "success", defaultText: "Completed" },
  idle: { icon: Clock, variant: "neutral-subtle", defaultText: "Idle" },
  error: { icon: XCircle, variant: "destructive", defaultText: "Error" },
  warning: { icon: AlertCircle, variant: "warning", defaultText: "Warning" },
  processing: { icon: Loader2, variant: "running", defaultText: "Processing" },
  paused: { icon: Pause, variant: "neutral-subtle", defaultText: "Paused" },
} as const;

export function StatusBadge({
  status,
  text,
  animate = false,
  className
}: StatusBadgeProps) {
  const config = statusConfig[status];
  const Icon = config.icon;
  const displayText = text || config.defaultText;

  return (
    <Badge
      variant={config.variant}
      className={cn(
        "flex items-center gap-1.5 px-2 py-1",
        className
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn(
          "w-3 h-3",
          animate && (status === "processing" || status === "running") && "motion-safe:animate-spin"
        )}
      />
      <span className="text-xs">{displayText}</span>
    </Badge>
  );
}