/**
 * Utility functions for working with cron expressions.
 * Cron format used: "[CRON_TZ=<zone> ]minutes hours * * dow"
 *
 * New schedules are saved as wall-clock times in the schedule's timezone with a
 * `CRON_TZ=` prefix, which the backend scheduler (robfig/cron) understands. Older
 * schedules have no prefix and their fields are UTC times.
 */

const CRON_TZ_PREFIX = /^(?:CRON_TZ|TZ)=(\S+)\s+/;

/**
 * The five cron fields, without a leading `CRON_TZ=<zone>` prefix.
 */
export function cronFields(cronExpression?: string): string[] {
  return (cronExpression ?? "").trim().replace(CRON_TZ_PREFIX, "").split(/\s+/).filter(Boolean);
}

/**
 * The zone named by a `CRON_TZ=` prefix, or undefined for older UTC crons.
 */
export function cronTimezone(cronExpression?: string): string | undefined {
  return (cronExpression ?? "").trim().match(CRON_TZ_PREFIX)?.[1];
}

/**
 * Pins a wall-clock cron to the schedule's timezone, so a 9:00 run stays at 9:00
 * local time across DST changes.
 */
export function withCronTimezone(cronExpression: string, timezone: string): string {
  return cronExpression ? `CRON_TZ=${timezone} ${cronExpression}` : "";
}

/**
 * Derives a human-readable scheduling mode label for display (e.g. in a table),
 * distinguishing the interval sub-modes (Every Day / Days of Week / Regular Intervals)
 * that all share the same backend `mode: 'interval'` value and are only
 * distinguishable via the cron expression's shape.
 *
 * @param mode - Backend schedule mode ('once' | 'interval' | 'manual')
 * @param cronExpression - Cron expression, optionally with a CRON_TZ= prefix
 * @returns Display label, e.g. 'Once', 'Every day', 'Days of week', 'Regular intervals'
 */
export function getScheduleModeLabel(mode: string, cronExpression?: string): string {
  if (mode === 'once') {
    return 'Once';
  }
  if (mode === 'manual') {
    return 'Manual';
  }
  if (mode !== 'interval' || !cronExpression) {
    return mode.charAt(0).toUpperCase() + mode.slice(1);
  }

  const [minute, hour, , , dayOfWeek] = cronFields(cronExpression);

  if (dayOfWeek && dayOfWeek !== '*') {
    return 'Days of week';
  }
  if (minute && (minute.includes('/') || minute.includes('-'))) {
    return 'Regular intervals';
  }
  // Hourly runs: "0 * * * *" or "30 9-17 * * *"
  if (hour && !/^\d+$/.test(hour)) {
    return 'Regular intervals';
  }
  return 'Every day';
}

/**
 * Builds a cron expression from a time string.
 *
 * @param timeStr - Time string in HH:MM format
 * @returns Cron expression in format "minutes hours * * *"
 *
 * @example
 *   buildCronFromTime('14:30') // Returns '30 14 * * *'
 *   buildCronFromTime('09:00') // Returns '0 9 * * *'
 */
export function buildCronFromTime(timeStr: string): string {
  if (!timeStr) {
    return "";
  }

  const [hours, minutes] = timeStr.split(":").map(Number);
  return `${minutes || 0} ${hours || 0} * * *`;
}

/**
 * Builds a cron expression for "At Regular Intervals" mode: run every N minutes
 * within a daily window. Uses 24h hours. A window whose end is earlier than its
 * start passes midnight (22:00-02:00 runs from 22:00 to 02:00 the next day).
 *
 * @param intervalMinutes - Run every this many minutes (1-60). A 5-field cron's
 *   minute field only spans 0-59, so larger steps can't be expressed.
 * @param startHour - Start of window (0-23)
 * @param startMin - Start minute (0-59)
 * @param endHour - End of window (0-23)
 * @param endMin - End minute (0-59)
 * @returns Cron expression, or "" when the window has no run
 */
export function buildCronForInterval(
  intervalMinutes: number,
  startHour: number,
  startMin: number,
  endHour: number,
  endMin: number,
): string {
  if (intervalMinutes < 1 || intervalMinutes > 60) {
    return "";
  }

  const clampInt = (n: number, min: number, max: number) =>
    Math.max(min, Math.min(max, Number.isFinite(n) ? n : min));

  const sh = clampInt(startHour, 0, 23);
  const eh = clampInt(endHour, 0, 23);
  const sm = clampInt(startMin, 0, 59);
  const em = clampInt(endMin, 0, 59);
  const range = (from: number, to: number) => (from === to ? `${from}` : `${from}-${to}`);

  // Window inside one hour: an inclusive minute range.
  if (sh === eh && em >= sm) {
    if (sm === em || intervalMinutes === 60) {
      return `${sm} ${sh} * * *`;
    }
    return `${sm}-${em}/${intervalMinutes} ${sh} * * *`;
  }

  // Each hour runs at sm, sm+step, ... A single step can't encode an end-minute cutoff,
  // so the last hour is included only if its first run (at sm) is not after em.
  const lastHour = em >= sm ? eh : (eh + 23) % 24;
  // A window that passes midnight becomes two hour ranges, e.g. "22-23,0-1".
  const hourPart = lastHour >= sh ? range(sh, lastHour) : `${range(sh, 23)},${range(0, lastHour)}`;
  let minutePart = `${sm}/${intervalMinutes}`;
  if (intervalMinutes === 60) {
    minutePart = `${sm}`;
  } else if (sm === 0) {
    minutePart = `*/${intervalMinutes}`;
  }
  return `${minutePart} ${hourPart} * * *`;
}

/**
 * Builds a cron expression for "Days Of The Week" mode: run at a specific time
 * on selected days. Day-of-week in cron: 0=Sunday, 1=Monday, ..., 6=Saturday.
 *
 * @param hour24 - Hour in 24h format (0-23)
 * @param minute - Minute (0-59)
 * @param days - Day-of-week numbers (0-6, 0=Sun)
 * @returns Cron expression e.g. "30 14 * * 1,2,3,4,5" for weekdays at 2:30pm
 */
export function buildCronForDays(hour24: number, minute: number, days: string[]): string {
  if (!days.length) {
    return "";
  }
  const sortedDays = [...days]
    .map((d) => (typeof d === "string" ? parseInt(d, 10) : d))
    .filter((n) => !Number.isNaN(n) && n >= 0 && n <= 6)
    .sort((a, b) => a - b);
  if (sortedDays.length === 0) {
    return "";
  }
  const dayPart = [...new Set(sortedDays)].join(",");
  return `${minute} ${hour24} * * ${dayPart}`;
}
