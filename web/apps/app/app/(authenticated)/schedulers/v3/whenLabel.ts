export function displayZone(schedule: {
  userTimezone?: string | null;
  timezone?: string | null;
}): string {
  const user = schedule.userTimezone?.trim();
  if (user) return user;
  const legacy = schedule.timezone?.trim();
  if (legacy) return legacy;
  return "UTC";
}

export function nextLabel(iso: string | null | undefined, zone: string): string {
  if (typeof iso !== "string" || iso.trim() === "") return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  try {
    return new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      day: "numeric",
      month: "short",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    }).format(date);
  } catch {
    return "";
  }
}

export function whenDetail(on: boolean, next: string, zone: string): string {
  if (!on) return `${zone}. Off`;
  if (next) return `${zone}. Next ${next}`;
  return `${zone}. No more runs`;
}
