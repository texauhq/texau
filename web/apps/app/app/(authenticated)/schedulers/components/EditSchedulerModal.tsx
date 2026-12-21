'use client';

import {
  type ConditionOperator,
  FilterBuilder,
  MULTI_VALUE_OPERATORS,
  NO_VALUE_OPERATORS,
  type FilterCondition,
} from '@/components/FilterBuilder';
import { useActiveWorkspace } from '@/hooks/useActiveWorkspace';
import { type ScheduleFilter, useSchedulersApi } from '@/services/schedulersApi';
import type { TableColumn } from '@/services/types';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@repo/design-system/components/ui/collapsible';
import { Input } from '@repo/design-system/components/ui/input';
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { toast } from '@repo/design-system/lib/utils';
import { Calendar, CalendarDays, CalendarRange, ChevronDown, ChevronLeft, ChevronRight, Clock3, InfoIcon, ListFilter, Sun, Table2, Timer, X } from 'lucide-react';
import type React from 'react';
import { useEffect, useEffectEvent, useId, useMemo, useRef, useState } from 'react';
import { buildCronForDays, buildCronForInterval, buildCronFromTime, cronFields, cronTimezone, withCronTimezone } from '@/utils/cronUtils';
import { getTodayInTimezone } from '@/utils/timezoneUtils';
import { DAYS, DaysOfWeekSelector } from './DaysOfWeekSelector';
import { to12h, to24h } from './TimePicker';

interface InfoBoxProps {
  children: React.ReactNode;
}

const InfoBox: React.FC<InfoBoxProps> = ({ children }) => (
  <p className="flex items-start gap-1.5 text-xs text-muted-foreground">
    <InfoIcon className="mt-px size-3.5 shrink-0" aria-hidden="true" />
    <span>{children}</span>
  </p>
);

const fieldControl = 'h-[34px] min-w-0 border-border px-2 shadow-none md:text-sm';
const fieldLabel = 'text-xs font-medium';
const timingPair = 'grid grid-cols-2 gap-2 max-[299px]:grid-cols-1';

type BackendFilterCondition = Omit<FilterCondition, 'id'>;

/** UI scheduling mode; maps to API mode 'once' or 'interval' when saving */
export type SchedulingMode = 'once' | 'atRegularIntervals' | 'everyDay' | 'daysOfTheWeek';

const CADENCES = {
  once: { label: 'Once', description: 'One run on a specific date', icon: Calendar },
  atRegularIntervals: { label: 'Regular intervals', description: 'Run at a fixed interval', icon: Timer },
  everyDay: { label: 'Every day', description: 'One run per day at a set time', icon: Sun },
  daysOfTheWeek: { label: 'Days of week', description: 'Run on selected days', icon: CalendarDays },
} satisfies Record<SchedulingMode, { label: string; description: string; icon: React.ElementType }>;

interface SchedulerData {
  id: string;
  name: string;
  tableAssociated: {
    name: string;
    icon?: string;
  } | null;
  /** User's selected timezone (for UI display and cron conversion to UTC) */
  timezone?: string;
  /** User's selected timezone sent to backend (cron expression is converted to UTC) */
  userTimezone?: string;
  mode?: 'once' | 'interval';
  /** Which of the 4 scheduling options is selected (UI only) */
  schedulingMode?: SchedulingMode;
  startDate?: string;
  endDate?: string;
  startTime?: string;
  endTime?: string;
  /** At Regular Intervals: run every N minutes */
  intervalMinutes?: number;
  /** At Regular Intervals: daily window start/end (HH:MM) */
  startTimeEveryDay?: string;
  endTimeEveryDay?: string;
  /** Days Of The Week: 0=Sun .. 6=Sat (cron day-of-week) */
  selectedDays?: string[];
  /** Every Day / Days Of The Week: run-at time (12h) */
  runAtHour?: number;
  runAtMinute?: number;
  runAtPeriod?: 'am' | 'pm';
  /** Set when saving in interval mode; parent sends to API */
  cronExpression?: string;
  /** Filter payload in the same shape used by schedulers API */
  filter?: ScheduleFilter;
}

interface FilterGroup {
  id: string;
  operator: 'and' | 'or';
  conditions: FilterCondition[];
  groups?: FilterGroup[];
}

interface EditSchedulerModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  scheduler: SchedulerData | null;
  onSave: (data: SchedulerData) => Promise<void> | void;
  tableName?: string;
  tableId?: string;
  embedded?: boolean;
}


const TIMEZONE_OPTIONS = [

  { value: 'UTC', label: 'UTC (Coordinated Universal Time)' },

  { value: 'America/New_York', label: 'New York (EST/EDT)' },
  { value: 'America/Chicago', label: 'Chicago (CST/CDT)' },
  { value: 'America/Denver', label: 'Denver (MST/MDT)' },
  { value: 'America/Los_Angeles', label: 'Los Angeles (PST/PDT)' },

  { value: 'America/Toronto', label: 'Toronto (EST/EDT)' },
  { value: 'America/Vancouver', label: 'Vancouver (PST/PDT)' },

  { value: 'America/Sao_Paulo', label: 'São Paulo (BRT)' },
  { value: 'America/Mexico_City', label: 'Mexico City (CST/CDT)' },

  { value: 'Europe/London', label: 'London (GMT/BST)' },
  { value: 'Europe/Paris', label: 'Paris (CET/CEST)' },
  { value: 'Europe/Berlin', label: 'Berlin (CET/CEST)' },
  { value: 'Europe/Madrid', label: 'Madrid (CET/CEST)' },
  { value: 'Europe/Rome', label: 'Rome (CET/CEST)' },

  { value: 'Africa/Cairo', label: 'Cairo (EET)' },
  { value: 'Africa/Johannesburg', label: 'Johannesburg (SAST)' },

  { value: 'Asia/Dubai', label: 'Dubai (GST)' },
  { value: 'Asia/Kolkata', label: 'Kolkata (IST)' },
  { value: 'Asia/Karachi', label: 'Karachi (PKT)' },
  { value: 'Asia/Dhaka', label: 'Dhaka (BST)' },

  { value: 'Asia/Bangkok', label: 'Bangkok (ICT)' },
  { value: 'Asia/Singapore', label: 'Singapore (SGT)' },
  { value: 'Asia/Hong_Kong', label: 'Hong Kong (HKT)' },
  { value: 'Asia/Shanghai', label: 'Shanghai (CST)' },
  { value: 'Asia/Tokyo', label: 'Tokyo (JST)' },
  { value: 'Asia/Seoul', label: 'Seoul (KST)' },

  { value: 'Australia/Sydney', label: 'Sydney (AEST/AEDT)' },
  { value: 'Australia/Melbourne', label: 'Melbourne (AEST/AEDT)' },

  { value: 'Pacific/Auckland', label: 'Auckland (NZST/NZDT)' }
];



/**
 * Safely attempts to open the native date/time picker.
 * Falls back gracefully on browsers that don't support showPicker() (e.g., Safari < 16).
 * The input will still work normally through click-to-focus behavior.
 */
const safeShowPicker = (element: HTMLInputElement) => {
  try {
    if (typeof element.showPicker === 'function') {
      element.showPicker();
    }
    // If showPicker is not available, the native click behavior will handle it
  } catch {
    // Silently fail - some browsers throw on showPicker() in certain contexts
    // The input will still be interactive through normal click behavior
  }
};

/**
 * Converts a backend date value into YYYY-MM-DD for <input type="date">.
 *
 * Backend now returns UTC ISO strings (e.g. 2026-02-09T18:30:00Z).
 * We must render the *calendar date* in the schedule's timezone.
 */
const normalizeDateForDateInput = (value: string | undefined, timezone: string): string => {
  if (!value) {
    return '';
  }

  // Already normalized
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return value;
  }

  try {
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) {
      return '';
    }
    const formatter = new Intl.DateTimeFormat('en-CA', {
      timeZone: timezone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    });
    return formatter.format(d);
  } catch {
    // Fallback: best-effort to UTC date portion
    try {
      return new Date(value).toISOString().split('T')[0];
    } catch {
      return '';
    }
  }
};

/**
 * Converts UTC time (from cron expression) back to a specific timezone for display.
 * This is used for UTC-based schedules where we need to show the original
 * local time to the user instead of the UTC time from the cron expression.
 *
 * @param utcTimeStr - UTC time string in HH:MM format
 * @param timezone - Target timezone to convert to (e.g., 'Asia/Kolkata')
 * @returns Object with hour, minute, period in 12-hour format
 *
 * Example:
 *   convertUTCToLocalTimeForDisplay('18:30', 'Asia/Kolkata')
 *   Returns: { hour: 12, minute: 0, period: 'am' } (6:30 PM UTC = 12:00 AM IST)
 *
 * @param dateRef - Optional reference date (YYYY-MM-DD) in the target timezone.
 *                  Important for DST accuracy — the UTC offset depends on the date.
 *                  Defaults to today in the target timezone.
 */
function convertUTCToLocalTimeForDisplay(
  utcTimeStr: string,
  timezone: string,
  dateRef?: string,
) {
  try {
    // Use the provided reference date or fall back to today in the target timezone
    const ref = dateRef || getTodayInTimezone(timezone);
    const [year, month, day] = ref.split('-').map(Number);

    // Create a UTC date using the reference date so the offset matches the
    // schedule's actual date (critical around DST boundaries)
    const [hours, minutes] = utcTimeStr.split(':').map(Number);
    const utcDate = new Date(Date.UTC(year, month - 1, day, hours, minutes, 0, 0));

    // Format UTC time to wall-clock time in target timezone
    const timeFormatter = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      hour: 'numeric',
      minute: 'numeric',
      hour12: true,
    });

    const timeParts = timeFormatter.formatToParts(utcDate);
    const localHour = Number(timeParts.find(p => p.type === 'hour')?.value || '12');
    const localMinute = Number(timeParts.find(p => p.type === 'minute')?.value || '0');
    const dayPeriod = timeParts.find(p => p.type === 'dayPeriod')?.value?.toLowerCase() || 'am';
    const period = (dayPeriod === 'pm' ? 'pm' : 'am') as 'am' | 'pm';

    return { hour: localHour, minute: localMinute, period };
  } catch {
    // Fallback: parse UTC time as-is if conversion fails
    const [h, m] = utcTimeStr.split(':').map(Number);
    const { hour, period } = to12h(h);
    return { hour, minute: m, period };
  }
}

/**
 * Intervals the plan allows. startMinute is the minute a windowed cron starts each hour (0 without
 * a window). singleHour is a window inside one hour, which never wraps into the next hour.
 */
export function allowedIntervals(minimum: number, startMinute = 0, singleHour = false) {
  // The cron restarts every hour, so the gap from the last run of an hour to the first run of
  // the next can be shorter than the interval: */45 leaves 15 minutes, */16 leaves 12.
  return Array.from({ length: 60 }, (_, i) => i + 1).filter(minutes =>
    minutes >= minimum &&
      (singleHour || 60 - Math.floor((59 - startMinute) / minutes) * minutes >= minimum)
  );
}

/**
 * Infers the interval UI sub-mode (and fields) from a cron expression.
 *
 * Expected shapes in this UI:
 * - At Regular Intervals: every N minutes within an hour range (e.g. minute field "every N", hour field "H-H")
 * - Every Day:            run at a specific time every day (minute + hour, day-of-week is "*")
 * - Days Of The Week:     run at a specific time on selected days (day-of-week is a comma list)
 *
 * IMPORTANT: Cron expressions are always in UTC. This function converts UTC time back to
 * the user's display timezone for editing.
 *
 * @param cronExpression - The cron expression to parse (always in UTC)
 * @param userTimezone - Legacy timezone field from backend (may be UTC or user timezone)
 * @param displayTimezone - The user's display timezone (e.g., "Asia/Kolkata") for UTC-to-local conversion
 * @param dateRef - Optional reference date (YYYY-MM-DD) for DST-correct UTC→local conversion.
 *                  Typically the scheduler's start date or today in the display timezone.
 */
export const inferUiSchedulingFromCron = (
  cronExpression: string | undefined,
  userTimezone?: string,
  displayTimezone?: string,
  dateRef?: string,
): (Partial<SchedulerData> & { schedulingMode?: SchedulingMode }) => {
  if (!cronExpression) {
    return {};
  }

  const parts = cronFields(cronExpression);
  if (parts.length < 5) {
    return {};
  }

  // Zoned crons (CRON_TZ=) already hold wall-clock times; only older UTC crons need converting.
  if (cronTimezone(cronExpression)) {
    displayTimezone = undefined;
  }

  const [minPart, rawHourPart, dom, month, dow] = parts;
  // A window that passes midnight is saved as two hour ranges ("22-23,0-1"); read it as first-last.
  const hourPart = rawHourPart.includes(',')
    ? `${rawHourPart.match(/^\d+/)?.[0] ?? '0'}-${rawHourPart.match(/\d+$/)?.[0] ?? '23'}`
    : rawHourPart;

  const clampInt = (n: number, min: number, max: number) => Math.max(min, Math.min(max, n));

  const parseMinute = (s: string) => {
    const n = Number.parseInt(s, 10);
    return Number.isFinite(n) ? clampInt(n, 0, 59) : 0;
  };
  const parseHour = (s: string) => {
    const n = Number.parseInt(s, 10);
    return Number.isFinite(n) ? clampInt(n, 0, 23) : 0;
  };

  // At Regular Intervals:
  // - "*/N" hourRange * * *
  // - "M/N"  hourRange * * *   (minute offset)
  // - "M-E/N" H-H * * *        (single-hour inclusive window)
  // - "M H1-H2 * * *" (every hour at minute M)
  const intervalFromStep = (() => {
    if (minPart.startsWith('*/')) {
      const n = Number.parseInt(minPart.slice(2), 10);
      return Number.isFinite(n) ? n : undefined;
    }
    // "M/N" or "M-E/N"
    if (minPart.includes('/')) {
      const stepStr = minPart.split('/')[1];
      const n = Number.parseInt(stepStr ?? '', 10);
      return Number.isFinite(n) ? n : undefined;
    }
    return undefined;
  })();

  // Handle explicit hourly interval: "M H1-H2 * * *" (every hour at minute M)
  if (intervalFromStep == null && /^\d+$/.test(minPart) && /^(\d+)-(\d+)$/.test(hourPart)) {
    // e.g. "30 3-11 * * *" means every hour at minute 30 from 3 to 11
    const startMinute = parseMinute(minPart);
    const [startHRaw, endHRaw] = hourPart.split('-');
    let startH = parseHour(startHRaw ?? '9');
    let endH = parseHour(endHRaw ?? '17');
    let convertedStartMinute = startMinute;
    let convertedEndMinute = startMinute;

    // IMPORTANT: Check for defaults using the ORIGINAL UTC values BEFORE timezone conversion
    const isDefaultEndTimeUTC = endH === 23;
    const isDefaultStartTimeUTC = startH === 0 && startMinute === 0;

    if (displayTimezone) {
      const startUtcTimeStr = `${String(startH).padStart(2, '0')}:${String(startMinute).padStart(2, '0')}`;
      const endUtcTimeStr = `${String(endH).padStart(2, '0')}:${String(startMinute).padStart(2, '0')}`;
      const startLocal = convertUTCToLocalTimeForDisplay(startUtcTimeStr, displayTimezone, dateRef);
      const endLocal = convertUTCToLocalTimeForDisplay(endUtcTimeStr, displayTimezone, dateRef);
      startH = to24h(startLocal.hour, startLocal.period);
      endH = to24h(endLocal.hour, endLocal.period);
      convertedStartMinute = startLocal.minute;
      convertedEndMinute = endLocal.minute;
    }

    const startTimeStr = `${String(startH).padStart(2, '0')}:${String(convertedStartMinute).padStart(2, '0')}`;
    const endTimeStr = `${String(endH).padStart(2, '0')}:${String(convertedEndMinute).padStart(2, '0')}`;

    return {
      schedulingMode: 'atRegularIntervals',
      intervalMinutes: 60,
      startTimeEveryDay: isDefaultStartTimeUTC ? '' : startTimeStr,
      endTimeEveryDay: isDefaultEndTimeUTC ? '' : endTimeStr,
    };
  }

  if (intervalFromStep != null) {
    const interval = intervalFromStep;
    const intervalMinutes =
      Number.isFinite(interval) && interval >= 1 && interval <= 1440 ? interval : undefined;

    // minute field can be:
    // - "*/N"         => offset 0
    // - "M/N"         => offset M
    // - "M-E/N"       => inclusive minute window (usually single hour)
    let startMinute = 0;
    let endMinute: number | undefined;
    if (minPart.startsWith('*/')) {
      startMinute = 0;
    } else if (minPart.includes('/')) {
      const base = (minPart.split('/')[0] ?? '').trim(); // "M" or "M-E"
      if (base.includes('-')) {
        const [startRaw, endRaw] = base.split('-');
        startMinute = parseMinute(startRaw ?? '0');
        endMinute = parseMinute(endRaw ?? '59');
      } else {
        startMinute = parseMinute(base || '0');
      }
    }

    // Helper function to find the end time boundary from a cron interval pattern
    // The cron pattern "start/interval" generates executions at: start, start+interval, start+2*interval, ...
    // We need to find the user's intended boundary by preferring "rounder" time boundaries
    const findEndTimeBoundary = (startMin: number, intervalMin: number, endH: number, startH: number): { hour: number; minute: number } => {
      // Special case: if interval is 60, it runs once per hour at startMin
      if (intervalMin === 60) {
        return { hour: endH, minute: startMin };
      }

      // Calculate the start time in minutes from midnight
      const startOffsetMinutes = startH * 60 + startMin;

      // The end of the hour range (exclusive boundary)
      const endOfRangeMinutes = (endH + 1) * 60;

      // Find all execution times by stepping through the interval
      const executions: number[] = [];
      for (let offset = startOffsetMinutes; offset < endOfRangeMinutes; offset += intervalMin) {
        executions.push(offset);
      }

      if (executions.length === 0) {
        return { hour: endH, minute: startMin };
      }

      // Filter executions to only those in the end hour
      const endHourExecutions = executions.filter(exec => {
        const execHour = Math.floor(exec / 60);
        return execHour === endH;
      });

      if (endHourExecutions.length === 0) {
        // No executions in end hour, return the last execution overall
        const lastExecution = executions[executions.length - 1];
        return { hour: Math.floor(lastExecution / 60), minute: lastExecution % 60 };
      }

      // Define "preference" for different minute values based on how "round" they are
      // Lower preference value = more preferred
      const getBoundaryPreference = (minute: number, interval: number): number => {
        // For 15-minute intervals, prefer :30 > :00 > :15 > :45
        if (interval === 15) {
          if (minute === 30) return 0; // :30 is most preferred (half hour)
          if (minute === 0) return 1;   // :00 is second (top of hour, but may be too early)
          if (minute === 15) return 2;  // :15 is third
          if (minute === 45) return 3;  // :45 is least preferred (creates extra interval)
        }

        // For other intervals, use general preferences
        if (minute === 0) return 0;      // :00 is most preferred
        if (minute === 30) return 1;     // :30 is second most preferred

        if (interval === 30) {
          if (minute === 30) return 0;
        }
        if (interval === 20) {
          if (minute === 20) return 1;
          if (minute === 40) return 2;
        }
        if (interval === 10) {
          if (minute === 30) return 0;
          if (minute === 20 || minute === 40) return 1;
          if (minute === 10 || minute === 50) return 2;
        }
        if (interval === 5) {
          if (minute === 30) return 0;
          if (minute % 15 === 0) return 1; // :15, :45
          if (minute % 10 === 0) return 2; // :10, :20, :40, :50
          return 3;
        }

        // For other intervals, prefer smaller minute values
        return minute;
      };

      // Find the most preferred boundary in the end hour
      let bestExec: { hour: number; minute: number; preference: number } | null = null;

      for (const exec of endHourExecutions) {
        const execMin = exec % 60;
        const preference = getBoundaryPreference(execMin, intervalMin);
        if (bestExec === null || preference < bestExec.preference) {
          bestExec = { hour: endH, minute: execMin, preference };
        }
      }

      return bestExec ? { hour: bestExec.hour, minute: bestExec.minute } : { hour: endH, minute: startMin };
    };

    // When hour is "*" (24/7), return empty strings - no defaults
    // User didn't provide any time constraints
    if (hourPart === '*') {
      return {
        schedulingMode: 'atRegularIntervals',
        intervalMinutes,
        startTimeEveryDay: '',
        endTimeEveryDay: '',
      };
    }

    if (hourPart.includes('-')) {
      const [startHRaw, endHRaw] = hourPart.split('-');
      let startH = parseHour(startHRaw ?? '9');
      let endH = parseHour(endHRaw ?? '17');
      let convertedStartMinute = startMinute;
      // Calculate the end time boundary (not just the last execution)
      // For patterns like "30/15", we need to find the user's intended boundary
      let endBoundary = { hour: endH, minute: endMinute ?? 59 };
      if (intervalMinutes != null && intervalMinutes < 60) {
        // For interval patterns, calculate the boundary time
        endBoundary = findEndTimeBoundary(startMinute, intervalMinutes, endH, startH);
      }
      let convertedEndMinute = endBoundary.minute;

      // IMPORTANT: Check for defaults using the ORIGINAL UTC values BEFORE timezone conversion
      // This is because after conversion to user timezone, 23:59 UTC becomes something else
      // We detect defaults by checking:
      // 1. End boundary is at the maximum (endH with minute 59 or at the last execution)
      // 2. OR the calculated boundary equals the end of the hour range
      const originalEndHour = endBoundary.hour;
      const originalEndMinute = endBoundary.minute;
      const isDefaultEndTimeUTC = originalEndMinute === 59 || originalEndHour === 23;
      const isDefaultStartTimeUTC = startH === 0 && startMinute === 0;

      // Convert UTC time to display timezone
      if (displayTimezone) {
        const startUtcTimeStr = `${String(startH).padStart(2, '0')}:${String(startMinute).padStart(2, '0')}`;
        const endUtcTimeStr = `${String(endBoundary.hour).padStart(2, '0')}:${String(endBoundary.minute).padStart(2, '0')}`;

        // Parse as 24-hour time, convert to local timezone
        const startLocal = convertUTCToLocalTimeForDisplay(startUtcTimeStr, displayTimezone, dateRef);
        const endLocal = convertUTCToLocalTimeForDisplay(endUtcTimeStr, displayTimezone, dateRef);

        // Convert back to 24-hour for HH:MM format
        startH = to24h(startLocal.hour, startLocal.period);
        endH = to24h(endLocal.hour, endLocal.period);
        convertedStartMinute = startLocal.minute;
        convertedEndMinute = endLocal.minute;
      }

      const startTimeStr = `${String(startH).padStart(2, '0')}:${String(convertedStartMinute).padStart(2, '0')}`;
      const endTimeStr = `${String(endH).padStart(2, '0')}:${String(convertedEndMinute).padStart(2, '0')}`;

      return {
        schedulingMode: 'atRegularIntervals',
        intervalMinutes,
        startTimeEveryDay: isDefaultStartTimeUTC ? '' : startTimeStr,
        endTimeEveryDay: isDefaultEndTimeUTC ? '' : endTimeStr,
      };
    }

    if (/^\d+$/.test(hourPart)) {
      let h = parseHour(hourPart);
      let convertedStartMinute = startMinute;
      // Calculate the end time boundary for single-hour schedules
      let endBoundary = { hour: h, minute: endMinute ?? 59 };
      if (intervalMinutes != null && intervalMinutes < 60) {
        // For interval patterns, calculate the boundary time
        endBoundary = findEndTimeBoundary(startMinute, intervalMinutes, h, h);
      }
      let convertedEndMinute = endBoundary.minute;

      // IMPORTANT: Check for defaults using the ORIGINAL UTC values BEFORE timezone conversion
      const isDefaultEndTimeUTC = endBoundary.minute === 59;

      // Convert UTC time to display timezone
      if (displayTimezone) {
        const startUtcTimeStr = `${String(h).padStart(2, '0')}:${String(startMinute).padStart(2, '0')}`;
        const endUtcTimeStr = `${String(endBoundary.hour).padStart(2, '0')}:${String(endBoundary.minute).padStart(2, '0')}`;
        const startLocal = convertUTCToLocalTimeForDisplay(startUtcTimeStr, displayTimezone, dateRef);
        const endLocal = convertUTCToLocalTimeForDisplay(endUtcTimeStr, displayTimezone, dateRef);

        // Convert back to 24-hour for HH:MM format
        h = to24h(startLocal.hour, startLocal.period);
        convertedStartMinute = startLocal.minute;
        convertedEndMinute = endLocal.minute;
      }

      const timeStr = `${String(h).padStart(2, '0')}:${String(convertedStartMinute).padStart(2, '0')}`;
      // For single hour schedules with interval, end boundary might differ from start
      const endTimeStr = `${String(h).padStart(2, '0')}:${String(convertedEndMinute).padStart(2, '0')}`;

      // If start and end times are different, it's an interval schedule
      // Only show start time if end was a default (59 in UTC)
      if (convertedStartMinute !== convertedEndMinute) {
        return {
          schedulingMode: 'atRegularIntervals',
          intervalMinutes,
          startTimeEveryDay: timeStr,
          endTimeEveryDay: isDefaultEndTimeUTC ? '' : endTimeStr,
        };
      }

      // Same start and end - just show one time
      return {
        schedulingMode: 'atRegularIntervals',
        intervalMinutes,
        startTimeEveryDay: timeStr,
        endTimeEveryDay: timeStr,
      };
    }

    // Fallback for unrecognized patterns - return empty strings
    return {
      schedulingMode: 'atRegularIntervals',
      intervalMinutes,
      startTimeEveryDay: '',
      endTimeEveryDay: '',
    };
  }

  // Days of the week: M H * * D[,D...]
  if (dow && dow !== '*' && dow !== '?') {
    const utcDays = dow
      .split(',')
      .map((d) => Number.parseInt(d, 10))
      .filter((n) => Number.isFinite(n) && n >= 0 && n <= 6);

    const hour24 = parseHour(hourPart);
    let minute = parseMinute(minPart);

    // IMPORTANT: Cron expressions are always stored in UTC in the backend.
    // Convert UTC time from cron to the user's display timezone.
    let { hour, period } = to12h(hour24);
    let dayDelta = 0;
    if (displayTimezone) {
      // Convert UTC time from cron back to user's timezone for display
      const utcTimeStr = `${String(hour24).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
      const localTime = convertUTCToLocalTimeForDisplay(utcTimeStr, displayTimezone, dateRef);
      hour = localTime.hour;
      minute = localTime.minute;
      period = localTime.period;

      // Compute day delta: UTC-to-local conversion may shift to next/previous day
      // Use the reference date so the offset is DST-correct
      const ref = dateRef || getTodayInTimezone(displayTimezone);
      const [refY, refM, refD] = ref.split('-').map(Number);
      const utcRef = new Date(Date.UTC(refY, refM - 1, refD, hour24, minute, 0));
      const localDateStr = new Intl.DateTimeFormat('en-CA', {
        timeZone: displayTimezone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).format(utcRef);
      const [, , localDay] = localDateStr.split('-').map(Number);
      dayDelta = localDay - utcRef.getUTCDate(); // +1 = next day, -1 = prev day, 0 = same
    }

    // Shift UTC day numbers back to local day numbers
    const localDays = utcDays
      .map((d) => ((d + dayDelta) % 7 + 7) % 7)
      .map((n) => String(n));

    return {
      schedulingMode: 'daysOfTheWeek',
      selectedDays: localDays,
      runAtHour: hour,
      runAtMinute: minute,
      runAtPeriod: period,
    };
  }

  // Every day: M H * * *
  if (dom === '*' && month === '*' && (dow === '*' || dow === '?')) {
    const hour24 = parseHour(hourPart);
    let minute = parseMinute(minPart);

    // IMPORTANT: Cron expressions are always stored in UTC in the backend.
    // Convert UTC time from cron to the user's display timezone.
    let { hour, period } = to12h(hour24);
    if (displayTimezone) {
      // Convert UTC time from cron back to user's timezone for display
      const utcTimeStr = `${String(hour24).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
      const localTime = convertUTCToLocalTimeForDisplay(utcTimeStr, displayTimezone, dateRef);
      hour = localTime.hour;
      minute = localTime.minute;
      period = localTime.period;
    }

    return {
      schedulingMode: 'everyDay',
      runAtHour: hour,
      runAtMinute: minute,
      runAtPeriod: period,
    };
  }

  return {};
};

/**
 * Gets a sensible default time in 12-hour format for new schedulers.
 * Returns current time + 5 minutes, rounded to next 5-minute slot.
 *
 * @param timezone - The timezone to get current time for
 * @returns Object with hour, minute, period in 12-hour format
 */
const getDefaultTimeFor12HourPicker = (timezone: string): { hour: number; minute: number; period: 'am' | 'pm' } => {
  try {
    const now = new Date();
    const formatter = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      hour: 'numeric',
      minute: 'numeric',
      hour12: false,
    });

    const parts = formatter.formatToParts(now);
    const currentHours = Number.parseInt(
      parts.find((p) => p.type === 'hour')?.value || '0',
      10
    );
    const currentMinutes = Number.parseInt(
      parts.find((p) => p.type === 'minute')?.value || '0',
      10
    );

    const totalMinutes = currentHours * 60 + currentMinutes;
    const stepMinutes = 5;
    const roundedMinutes = Math.ceil(totalMinutes / stepMinutes) * stepMinutes;
    const normalizedMinutes = roundedMinutes % 1440;
    const nextHours = Math.floor(normalizedMinutes / 60);
    const nextMins = normalizedMinutes % 60;

    const { hour, period } = to12h(nextHours);
    return { hour, minute: nextMins, period };
  } catch {
    // Fallback to 12:00 PM if calculation fails
    return { hour: 12, minute: 0, period: 'pm' };
  }
};

/**
 * Gets the minimum selectable time for the time input in the specified timezone.
 *
 * IMPORTANT: HTML <input type="time"> always works in the user's local browser timezone.
 * However, our scheduler stores times in the selected timezone. This creates a mismatch.
 *
 * Solution: We calculate the current time in the TARGET timezone and return it.
 * The actual validation in handleSave() uses Intl.DateTimeFormat for accuracy.
 *
 * Example: If current time in New York is 03:12, we return "03:15" (next 5-min slot).
 */
const getCurrentTimeInTimezone = (timezone: string): string => {
  try {
    const now = new Date();

    // Get current time in the target timezone using Intl.DateTimeFormat
    const formatter = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      hour: 'numeric',
      minute: 'numeric',
      hour12: false,
    });

    const parts = formatter.formatToParts(now);
    const currentHours = Number.parseInt(
      parts.find((p) => p.type === 'hour')?.value || '0',
      10
    );
    const currentMinutes = Number.parseInt(
      parts.find((p) => p.type === 'minute')?.value || '0',
      10
    );

    const totalMinutes = currentHours * 60 + currentMinutes;

    // Round up to next 5-minute increment (step="300" seconds)
    const stepMinutes = 5;
    const roundedMinutes = Math.ceil(totalMinutes / stepMinutes) * stepMinutes;

    // Handle day boundary (if rounding goes past midnight)
    const normalizedMinutes = roundedMinutes % 1440; // 1440 = 24 * 60

    const minHours = Math.floor(normalizedMinutes / 60);
    const minMins = normalizedMinutes % 60;

    return `${String(minHours).padStart(2, '0')}:${String(minMins).padStart(
      2,
      '0'
    )}`;
  } catch {
    // Fallback to browser local time if timezone is invalid
    const now = new Date();
    const currentHours = now.getHours();
    const currentMinutes = now.getMinutes();
    const totalMinutes = currentHours * 60 + currentMinutes;
    const stepMinutes = 5;
    const roundedMinutes =
      Math.ceil(totalMinutes / stepMinutes) * stepMinutes;
    const normalizedMinutes = roundedMinutes % 1440;
    const minHours = Math.floor(normalizedMinutes / 60);
    const minMins = normalizedMinutes % 60;

    return `${String(minHours).padStart(2, '0')}:${String(minMins).padStart(
      2,
      '0'
    )}`;
  }
};

function scheduleTimingLabel(form: Partial<SchedulerData>) {
  let timing = '';
  if (form.schedulingMode === 'atRegularIntervals') {
    const n = form.intervalMinutes;
    if (n) timing = n === 1 ? 'Every minute' : `Every ${n} minutes`;
  } else if (form.schedulingMode === 'everyDay' || form.schedulingMode === 'daysOfTheWeek') {
    timing = form.schedulingMode === 'everyDay' ? 'Daily' : DAYS
      .filter(day => form.selectedDays?.includes(day.value))
      .map(day => day.label).join(', ');
    if (timing && form.runAtHour !== undefined) {
      const hour = to24h(form.runAtHour, form.runAtPeriod ?? 'am');
      timing += ` at ${String(hour).padStart(2, '0')}:${String(form.runAtMinute ?? 0).padStart(2, '0')}`;
    }
  } else {
    timing = [form.startDate, form.startTime].filter(Boolean).join(' at ');
  }
  return timing;
}

export function suggestScheduleName(tableName: string | undefined, form: Partial<SchedulerData>) {
  const table = tableName?.trim();
  if (!table) return '';

  const timing = scheduleTimingLabel(form);
  return timing ? `${table} - ${timing}` : table;
}

export const EditSchedulerModal: React.FC<EditSchedulerModalProps> = ({
  open,
  onOpenChange,
  scheduler,
  onSave,
  tableName,
  tableId,
  embedded = false,
}) => {
  const { getWorkspaceTable, isAuthReady } = useWorkspaceTablesApi();
  const { getMinimumIntervalMinutes, isAuthReady: isScheduleAuthReady } = useSchedulersApi();
  const workspaceId = useActiveWorkspace()?.id;
  const [intervalLimit, setIntervalLimit] = useState<{ workspaceId: string; minutes: number | null } | null>(null);
  const [intervalLimitAttempt, setIntervalLimitAttempt] = useState(0);
  const workspaceLimit = intervalLimit?.workspaceId === workspaceId ? intervalLimit : null;
  const minIntervalMinutes = workspaceLimit?.minutes ?? null;
  const intervalLimitError = workspaceLimit?.minutes === null;

  useEffect(() => {
    setIntervalLimit(null);
    if (!open || !workspaceId || !isScheduleAuthReady) return;

    let current = true;
    void getMinimumIntervalMinutes(workspaceId).then(
      (minutes) => { if (current) setIntervalLimit({ workspaceId, minutes }); },
      () => { if (current) setIntervalLimit({ workspaceId, minutes: null }); },
    );
    return () => { current = false; };
  }, [open, workspaceId, isScheduleAuthReady, getMinimumIntervalMinutes, intervalLimitAttempt]);

  const [tableColumns, setTableColumns] = useState<TableColumn[]>([]);
  const [loadingColumns, setLoadingColumns] = useState(false);

  // Get user's timezone for default
  const userTimezone = typeof window !== 'undefined'
    ? Intl.DateTimeFormat().resolvedOptions().timeZone || 'America/New_York'
    : 'America/New_York';

  const [formData, setFormData] = useState<SchedulerData>({
    id: '',
    name: '',
    tableAssociated: null,
    timezone: userTimezone,
    mode: 'once',
    schedulingMode: 'once',
    startDate: '',
    endDate: '',
    startTime: '',
    endTime: '',
    intervalMinutes: undefined,
    startTimeEveryDay: '',
    endTimeEveryDay: '',
    selectedDays: [],
    runAtHour: undefined,
    runAtMinute: undefined,
    runAtPeriod: 'am',
    filter: {
      advancedFilter: {
        operator: 'and',
        conditions: [],
        groups: [],
      },
    },
  });

  const [nameEdited, setNameEdited] = useState(false);
  const scheduleName = scheduler || nameEdited ? formData.name : suggestScheduleName(tableName, formData);
  const [isChoosingCadence, setIsChoosingCadence] = useState(!scheduler);
  const selectedCadenceButton = useRef<HTMLButtonElement>(null);
  const backButton = useRef<HTMLButtonElement>(null);
  const fieldId = useId();

  const [conditions, setConditions] = useState<FilterCondition[]>([]);
  const [filterOperator, setFilterOperator] = useState<'and' | 'or'>('and');
  const [isTimeInvalid, setIsTimeInvalid] = useState(false);
  const [currentTime, setCurrentTime] = useState(Date.now()); // Track current time for real-time updates

  // Memoize timezone-based date/time calculations to avoid recalculating on every render
  const todayInTimezone = useMemo(
    () => getTodayInTimezone(formData.timezone || 'America/New_York'),
    [formData.timezone]
  );

  const minStartTime = useMemo(
    () => formData.startDate === todayInTimezone
      ? getCurrentTimeInTimezone(formData.timezone || 'America/New_York')
      : undefined,
    [formData.startDate, formData.timezone, todayInTimezone, currentTime]
  );

  // Fetch table columns when modal opens
  useEffect(() => {
    let isMounted = true;

    const fetchTableColumns = async () => {
      if (!open || !tableId || !isAuthReady) {
        return;
      }

      try {
        setLoadingColumns(true);
        const response = await getWorkspaceTable(tableId);
        if (isMounted) {
          const columns = response?.data?.columns || [];
          setTableColumns(columns);
        }
      } catch (_error) {
        // TODO: Add Sentry.captureException for column fetch failures
        if (isMounted) {
          setTableColumns([]);
        }
      } finally {
        if (isMounted) {
          setLoadingColumns(false);
        }
      }
    };

    fetchTableColumns();

    return () => {
      isMounted = false;
    };
  }, [open, tableId, isAuthReady, getWorkspaceTable]);

  // Clear columns when modal closes or tableId changes
  useEffect(() => {
    if (!open) {
      setTableColumns([]);
      setLoadingColumns(false);
      setIsTimeInvalid(false); // Reset time validation state
    }
  }, [open]);

  // Reset time invalid state when date or timezone changes
  useEffect(() => {
    setIsTimeInvalid(false);
  }, [formData.startDate, formData.timezone]);

  // Update current time every minute for real-time minStartTime calculation
  useEffect(() => {
    // Only run timer when modal is open
    if (!open) {
      return;
    }

    // Update immediately
    setCurrentTime(Date.now());

    // Set up interval to update every minute (60 seconds)
    const interval = setInterval(() => {
      setCurrentTime(Date.now());
    }, 60000); // 60000 ms = 1 minute

    // Cleanup interval on unmount or when modal closes
    return () => {
      clearInterval(interval);
    };
  }, [open]);

  // Validate and clear dates when timezone changes (selected date might now be in the past)
  useEffect(() => {
    if (!formData.timezone) {
      return;
    }

    const todayInTimezone = getTodayInTimezone(formData.timezone);

    setFormData(prev => {
      let updated = { ...prev };

      // Clear startDate if it's now in the past for the new timezone
      if (prev.startDate && prev.startDate < todayInTimezone) {
        updated = { ...updated, startDate: '' };
      }

      // Clear endDate if it's now before today or before startDate
      const minEndDate = updated.startDate || todayInTimezone;
      if (prev.endDate && prev.endDate < minEndDate) {
        updated = { ...updated, endDate: '' };
      }

      return updated;
    });
  }, [formData.timezone]);

  const resetDraft = useEffectEvent(() => {
    if (open) {
      setNameEdited(false);
      setIsChoosingCadence(!scheduler);
      if (scheduler) {
        const filter = scheduler.filter || {
          advancedFilter: {
            operator: 'and',
            conditions: [],
            groups: [],
          },
        };
        const schedulerTimezone =
          cronTimezone(scheduler.cronExpression) || scheduler.timezone || (scheduler as unknown as { userTimezone?: string }).userTimezone || userTimezone;

        // Use the scheduler's start date (or today in its timezone) as the
        // reference date so UTC→local conversion uses the correct DST offset.
        const cronDateRef =
          normalizeDateForDateInput(scheduler.startDate, schedulerTimezone) ||
          getTodayInTimezone(schedulerTimezone);

        const cronInferred = inferUiSchedulingFromCron(
          scheduler.cronExpression,
          scheduler.userTimezone,
          scheduler.timezone,
          cronDateRef,
        );
        const mode =
          scheduler.mode ||
          (cronInferred.schedulingMode && cronInferred.schedulingMode !== 'once' ? 'interval' : 'once');

        const schedulingMode =
          scheduler.schedulingMode ??
          (mode === 'interval' ? (cronInferred.schedulingMode ?? 'everyDay') : 'once');

        const runAtHour = cronInferred.runAtHour ?? scheduler.runAtHour ?? 12;
        const runAtMinute = cronInferred.runAtMinute ?? scheduler.runAtMinute ?? 0;
        const runAtPeriod = (cronInferred.runAtPeriod ?? scheduler.runAtPeriod ?? 'am') as 'am' | 'pm';

        // Check if backend explicitly sent start/end times (for future-proofing)
        const hasExplicitTimesFromBackend =
          (scheduler as any).startTimeEveryDay != null ||
          (scheduler as any).endTimeEveryDay != null;

        // Check if the cron expression has an explicit hour range (e.g., "7-17" in "0/60 7-17 * * *")
        // This indicates the user set specific start/end times when creating the scheduler.
        // If hour is "*" (e.g., "*/15 * * * *"), it's a 24/7 schedule with no time restrictions.
        const cronParts = cronFields(scheduler.cronExpression);
        const hourPart = cronParts && cronParts.length >= 2 ? cronParts[1] : '';
        const hasHourRangeInCron = /[-,]/.test(hourPart);

        setFormData({
          ...scheduler,
          ...cronInferred,
          timezone: schedulerTimezone,
          mode,
          schedulingMode,
          startDate: normalizeDateForDateInput(scheduler.startDate, schedulerTimezone),
          endDate: normalizeDateForDateInput(scheduler.endDate, schedulerTimezone),
          startTime: scheduler.startTime || '',
          endTime: scheduler.endTime || '',
          intervalMinutes: cronInferred.intervalMinutes ?? scheduler.intervalMinutes,
          // For 24/7 schedules (hourPart is "*"), always infer from cron (returns empty)
          // For time window schedules, use backend values if available, otherwise inferred
          startTimeEveryDay: hasHourRangeInCron
            ? ((scheduler as any).startTimeEveryDay || cronInferred.startTimeEveryDay || '')
            : (cronInferred.startTimeEveryDay ?? ''),
          endTimeEveryDay: hasHourRangeInCron
            ? ((scheduler as any).endTimeEveryDay || cronInferred.endTimeEveryDay || '')
            : (cronInferred.endTimeEveryDay ?? ''),
          selectedDays: cronInferred.selectedDays ?? scheduler.selectedDays ?? [],
          runAtHour,
          runAtMinute,
          runAtPeriod,
          filter,
        });

        // Load existing filter conditions and operator
        const existingConditions = filter.advancedFilter?.conditions || [];
        const loadedOperator = filter.advancedFilter?.operator || 'and';
        setConditions(
          existingConditions.map((c, index) => ({
            id: `${Date.now()}-${index}-${Math.random().toString(36).substring(2, 11)}`,
            columnId: c.columnId || '',
            operator: c.operator as ConditionOperator,
            value: typeof c.value === 'string' || typeof c.value === 'number' ? String(c.value) : '',
            // Prefer `values`; fall back to legacy array-in-`value` payloads
            values: c.values ?? (Array.isArray(c.value) ? (c.value as string[]) : undefined),
          }))
        );
        setFilterOperator(loadedOperator);
      } else {
        // Get user's local timezone for default
        const userTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'America/New_York';
        // Default to today's date in the user's timezone
        const todayDate = getTodayInTimezone(userTimezone);
        setFormData({
          id: '',
          name: '',
          tableAssociated: tableName ? { name: tableName } : null,
          timezone: userTimezone,
          mode: 'once',
          schedulingMode: 'once',
          startDate: todayDate,
          endDate: '',
          startTime: '',
          endTime: '',
          intervalMinutes: undefined,
          startTimeEveryDay: '',
          endTimeEveryDay: '',
          selectedDays: [],
          runAtHour: undefined,
          runAtMinute: undefined,
          runAtPeriod: 'am',
          filter: {
            advancedFilter: {
              operator: 'and',
              conditions: [],
              groups: [],
            },
          },
        });
        setConditions([]);
        setFilterOperator('and');
      }
    }
  });

  useEffect(() => {
    // Parent renders can recreate the saved schedule object during a draft.
    resetDraft();
  }, [open, scheduler?.id, tableId]);

  useEffect(() => {
    if (open) {
      const target = isChoosingCadence ? selectedCadenceButton.current : backButton.current;
      target?.focus();
    }
  }, [open, isChoosingCadence]);

  // Validation helper - checks if all mandatory fields are filled
  // Mirrors buildCronForInterval: the start minute only shapes the cron when a window is set.
  const [startH, startM] = (formData.startTimeEveryDay ?? '').split(':').map(Number);
  const [endH, endM] = (formData.endTimeEveryDay ?? '').split(':').map(Number);
  const windowed = [startH, startM, endH, endM].every(Number.isFinite);
  const singleHour = windowed && (startH === endH ? endM >= startM : endM < startM && (endH + 23) % 24 === startH);
  const intervals = minIntervalMinutes === null ? [] : allowedIntervals(minIntervalMinutes, windowed ? startM : 0, singleHour);
  const firstAllowedInterval = intervals[0];

  useEffect(() => {
    if (!open || scheduler || formData.schedulingMode !== 'atRegularIntervals' || firstAllowedInterval === undefined) return;
    setFormData((current) => current.intervalMinutes === undefined
      ? { ...current, intervalMinutes: firstAllowedInterval }
      : current);
  }, [open, scheduler, formData.schedulingMode, firstAllowedInterval]);

  const isFormValid = () => {
    if (!scheduleName.trim()) return false;

    const sm = formData.schedulingMode ?? 'once';

    if (sm === 'once') {
      if (!formData.startDate || !formData.startTime) return false;
      if (isTimeInvalid) return false;
      return true;
    }

    if (sm === 'atRegularIntervals') {
      const interval = formData.intervalMinutes;
      if (interval == null || !intervals.includes(interval)) return false;
      return true;
    }

    if (sm === 'everyDay') return true;

    if (sm === 'daysOfTheWeek') {
      const days = formData.selectedDays ?? [];
      return days.length > 0;
    }

    return true;
  };

  const handleSave = async () => {
    if (!scheduleName.trim()) {
      toast.error('Schedule name is required');
      return;
    }

    const sm = formData.schedulingMode ?? 'once';

    if (sm === 'once') {
      if (!formData.startDate) {
        toast.error('Start date is required');
        return;
      }
      if (!formData.startTime) {
        toast.error('Start time is required');
        return;
      }
      const todayInTimezone = getTodayInTimezone(formData.timezone || 'America/New_York');
      if (formData.startDate < todayInTimezone) {
        toast.error('Start date cannot be in the past');
        return;
      }
      if (formData.startDate === todayInTimezone) {
        try {
          const [h, m] = formData.startTime.split(':').map(Number);
          const selectedTotal = h * 60 + m;
          const timezone = formData.timezone || 'America/New_York';
          const formatter = new Intl.DateTimeFormat('en-US', {
            timeZone: timezone,
            hour: 'numeric',
            minute: 'numeric',
            hour12: false,
          });
          const parts = formatter.formatToParts(new Date());
          const ch = Number.parseInt(parts.find((p) => p.type === 'hour')?.value ?? '0', 10);
          const cm = Number.parseInt(parts.find((p) => p.type === 'minute')?.value ?? '0', 10);
          const currentTotal = ch * 60 + cm;
          const rounded = Math.ceil(currentTotal / 5) * 5;
          if (selectedTotal < rounded) {
            toast.error('Start time cannot be in the past for today');
            return;
          }
        } catch {
          // skip if timezone invalid
        }
      }
      if (isTimeInvalid) {
        toast.error('Please select a valid start time');
        return;
      }
    } else {
      if (sm === 'atRegularIntervals') {
        const interval = formData.intervalMinutes;
        if (interval == null || !intervals.includes(interval)) {
          toast.error('Select an interval allowed by your plan.');
          return;
        }
        if (formData.startDate && formData.endDate && formData.startDate > formData.endDate) {
          toast.error('End date must be on or after start date');
          return;
        }
      }
      if (sm === 'daysOfTheWeek') {
        const days = formData.selectedDays ?? [];
        if (days.length === 0) {
          toast.error('Select at least one day');
          return;
        }
      }
      if (formData.startDate && formData.endDate && formData.startDate > formData.endDate) {
        toast.error('End date must be on or after start date');
        return;
      }
    }

    if (conditions.some((condition) =>
      !condition.columnId ||
      (!NO_VALUE_OPERATORS.has(condition.operator) &&
        !condition.values?.some((value) => value.trim()) &&
        !condition.value?.trim())
    )) {
      toast.error('Complete or remove each filter rule before saving the schedule.');
      return;
    }

    const userSelectedTimezone = formData.timezone || 'America/New_York';
    // Crons are saved as wall-clock times pinned to the schedule timezone (CRON_TZ=), so DST never shifts a run.

    let cronExpression: string | undefined;
    if (sm === 'atRegularIntervals') {
      const interval = formData.intervalMinutes ?? intervals[0];

      const hasStartTime = Boolean(formData.startTimeEveryDay?.trim());
      const hasEndTime = Boolean(formData.endTimeEveryDay?.trim());

      // Validation: If one time is provided, both must be provided
      if (hasStartTime !== hasEndTime) {
        toast.error('Please provide both Start Time and End Time, or leave both empty for 24/7 scheduling.');
        return;
      }

      // Both start and end times provided - use time-windowed cron
      if (hasStartTime && hasEndTime) {
        const startParts = formData.startTimeEveryDay!.split(':');
        const endParts = formData.endTimeEveryDay!.split(':');
        const startH = startParts[0] !== undefined ? Number(startParts[0]) : 0;
        const startM = startParts[1] !== undefined ? Number(startParts[1]) : 0;
        const endH = endParts[0] !== undefined ? Number(endParts[0]) : 0;
        const endM = endParts[1] !== undefined ? Number(endParts[1]) : 0;

        // Validate parsed values are numbers
        if ([startH, startM, endH, endM].some(isNaN)) {
          toast.error('Invalid time format. Please use HH:MM format.');
          return;
        }

        // Window times are wall-clock times in the schedule timezone; an end before the start passes midnight.
        cronExpression = withCronTimezone(buildCronForInterval(interval, startH, startM, endH, endM), userSelectedTimezone);

        // Check if cron generation failed
        if (!cronExpression) {
          console.error('Failed to generate cron with times:', { startTime: formData.startTimeEveryDay, endTime: formData.endTimeEveryDay, interval, timezone: userSelectedTimezone });
          toast.error('Failed to generate schedule. Please check start/end times and try again.');
          return;
        }
      }
      // Neither time provided - generate simple 24/7 interval cron.
      // A standard 5-field cron's minute field only spans 0-59, so a step above
      // 60 (e.g. "*/90") isn't representable and would silently run hourly instead.
      else if (interval > 60) {
        toast.error('Failed to generate schedule. Please check the interval and try again.');
        return;
      } else {
        // Example: interval=15 => "*/15 * * * *" (every 15 minutes, 24/7)
        // interval=60 => "0 * * * *" (every hour on the hour)
        cronExpression = withCronTimezone(interval === 60 ? '0 * * * *' : `*/${interval} * * * *`, userSelectedTimezone);
      }
    } else if (sm === 'everyDay') {
      const hour24 = to24h(formData.runAtHour ?? 12, formData.runAtPeriod ?? 'am');
      const minute = formData.runAtMinute ?? 0;
      const timeStr = `${String(hour24).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
      // Wall-clock time in the schedule timezone
      cronExpression = withCronTimezone(buildCronFromTime(timeStr), userSelectedTimezone);
    } else if (sm === 'daysOfTheWeek') {
      const hour24 = to24h(formData.runAtHour ?? 12, formData.runAtPeriod ?? 'am');
      const minute = formData.runAtMinute ?? 0;
      const days = formData.selectedDays ?? [];
      // Wall-clock time in the schedule timezone
      cronExpression = withCronTimezone(buildCronForDays(hour24, minute, days), userSelectedTimezone);
    }

    const updatedFormData: SchedulerData = {
      ...formData,
      name: scheduleName,
      mode: sm === 'once' ? 'once' : 'interval',
      // Send user's selected timezone in userTimezone field
      userTimezone: userSelectedTimezone,
      // Cron expression carries its timezone (CRON_TZ=); older crons without it are UTC
      // and the backend reads them that way
      ...(cronExpression != null ? { cronExpression } : {}),
      // Always set filter to current state (even if empty) to ensure deleted filters are removed
      filter: {
        ...formData.filter,
        advancedFilter: {
          ...formData.filter?.advancedFilter,
          operator: filterOperator,
          // Mirror the actions/views serializer: multi-value operators send `values`, others send `value`
          conditions: conditions.map((c) => ({
            columnId: c.columnId,
            operator: c.operator,
            ...(MULTI_VALUE_OPERATORS.has(c.operator)
              ? { values: c.values ?? c.value?.split(',').map((part) => part.trim()).filter(Boolean) ?? [] }
              : { value: c.value || '' }),
          })),
        },
      },
    };

    try {
      await onSave(updatedFormData);
      onOpenChange(false);
    } catch {
      // API client already shows the error toast; modal stays open for retry
    }
  };

  const schedulingMode = formData.schedulingMode ?? 'once';
  const recurringTime = formData.runAtHour === undefined
    ? ''
    : `${String(to24h(formData.runAtHour, formData.runAtPeriod ?? 'am')).padStart(2, '0')}:${String(formData.runAtMinute ?? 0).padStart(2, '0')}`;

  const changeRunTime = (value: string) => {
    if (schedulingMode === 'once') {
      if (value && minStartTime && value < minStartTime) {
        toast.error(`Please select a time after ${minStartTime}`);
        setIsTimeInvalid(true);
        return;
      }
      setIsTimeInvalid(false);
      setFormData((current) => ({ ...current, startTime: value }));
      return;
    }

    if (!value) {
      setFormData((current) => ({ ...current, runAtHour: undefined, runAtMinute: undefined, runAtPeriod: 'am' }));
      return;
    }
    const [hour24, minute] = value.split(':').map(Number);
    const { hour, period } = to12h(hour24);
    setFormData((current) => ({ ...current, runAtHour: hour, runAtMinute: minute, runAtPeriod: period }));
  };

  const hasFilterGroups = Boolean(formData.filter?.advancedFilter?.groups?.length);
  const filterSummary = hasFilterGroups
    ? 'Filters applied'
    : conditions.length ? `${conditions.length} ${conditions.length === 1 ? 'filter' : 'filters'}` : 'All rows';

  let runSummary = scheduleTimingLabel({ ...formData, runAtHour: formData.runAtHour ?? 12 });
  if (schedulingMode === 'atRegularIntervals') {
    if (minIntervalMinutes === null) {
      runSummary = intervalLimitError ? 'Interval limit unavailable' : 'Checking interval limit…';
    } else if (!intervals.includes(formData.intervalMinutes ?? 0)) {
      runSummary = 'Select an allowed interval';
    } else if (formData.startTimeEveryDay && formData.endTimeEveryDay) {
      runSummary += ` · ${formData.startTimeEveryDay}–${formData.endTimeEveryDay}`;
    }
  }

  const chooseCadence = (value: SchedulingMode) => {
    setFormData((current) => ({
      ...current,
      schedulingMode: value,
      mode: value === 'once' ? 'once' : 'interval',
      intervalMinutes: value === 'atRegularIntervals'
        ? current.intervalMinutes ?? intervals[0]
        : current.intervalMinutes,
    }));
    setIsChoosingCadence(false);
  };

  const Title = embedded ? 'h2' : SheetTitle;
  const close = () => onOpenChange(false);
  const timezone = formData.timezone;
  const timezoneOptions = timezone === 'Asia/Calcutta'
    ? TIMEZONE_OPTIONS.map((option) => option.value === 'Asia/Kolkata' ? { ...option, value: timezone } : option)
    : timezone && !TIMEZONE_OPTIONS.some((option) => option.value === timezone)
      ? [{ value: timezone, label: timezone.replace(/_/g, ' ') }, ...TIMEZONE_OPTIONS]
      : TIMEZONE_OPTIONS;

  const timezoneField = (
    <div className="flex min-w-0 flex-col gap-1">
      <label htmlFor={`${fieldId}-timezone`} className={fieldLabel}>Time zone</label>
      <Select value={timezone} onValueChange={(value) => setFormData({ ...formData, timezone: value })}>
        <SelectTrigger id={`${fieldId}-timezone`} className={`w-full ${fieldControl}`}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {timezoneOptions.map((option) => (
            <SelectItem key={option.value} value={option.value}>{option.label}</SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );

  const content = (
    <>
        <header className="flex h-12 shrink-0 items-center gap-2 border-b px-4">
          {!isChoosingCadence && (
            <Button ref={backButton} type="button" variant="ghost" size="icon-sm" className="size-6" aria-label="Back to cadence options" onClick={() => setIsChoosingCadence(true)}>
              <ChevronLeft />
            </Button>
          )}
          <Title className="min-w-0 flex-1 truncate text-sm font-semibold">
            {isChoosingCadence ? 'Schedule' : CADENCES[schedulingMode].label}
          </Title>
          {!embedded && <SheetDescription className="sr-only">
            {scheduler ? 'Edit when this table runs.' : 'Choose when this table runs.'}
          </SheetDescription>}
          <Button type="button" variant="ghost" size="icon-sm" className="size-6" aria-label="Close" onClick={close}>
            <X />
          </Button>
        </header>
        <div className="flex shrink-0 items-center gap-2 border-b bg-muted/50 px-4 py-2 text-xs text-muted-foreground">
          <Table2 className="size-4 shrink-0" aria-hidden="true" />
          <span className="truncate">{scheduler?.tableAssociated?.name || tableName || 'No table associated'}</span>
        </div>

        {isChoosingCadence && (
          <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-4">
            <h3 className="mb-1 text-sm font-semibold">How often should this table run?</h3>
            {(Object.keys(CADENCES) as SchedulingMode[]).map((value) => {
              const { label, description, icon: Icon } = CADENCES[value];
              return (
                <Button
                  key={value}
                  ref={schedulingMode === value ? selectedCadenceButton : undefined}
                  type="button"
                  variant="outline"
                  aria-label={label}
                  aria-describedby={`${fieldId}-${value}-description`}
                  className="h-auto min-h-[54px] w-full justify-start gap-2.5 whitespace-normal bg-card px-2.5 py-1.5 text-left shadow-none"
                  onClick={() => chooseCadence(value)}
                >
                  <span className="grid size-[30px] shrink-0 place-items-center rounded-md bg-running-soft text-running">
                    <Icon aria-hidden="true" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-semibold">{label}</span>
                    <span id={`${fieldId}-${value}-description`} className="block text-xs font-normal text-muted-foreground">{description}</span>
                  </span>
                  <ChevronRight className="text-muted-foreground" aria-hidden="true" />
                </Button>
              );
            })}
          </div>
        )}

        <div hidden={isChoosingCadence} className={isChoosingCadence ? 'hidden' : 'flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4'}>
          <div className="flex flex-col gap-1">
            <label htmlFor={`${fieldId}-name`} className={fieldLabel}>
              Schedule name
            </label>
            <Input
              id={`${fieldId}-name`}
              inputClassName={fieldControl}
              type="text"
              value={scheduleName}
              onChange={(e) => {
                setNameEdited(true);
                setFormData({ ...formData, name: e.target.value });
              }}
              placeholder="Enter unique schedule name"
            />
          </div>

          <section className="flex flex-col gap-2.5">
            <h3 className="text-sm font-semibold">Timing</h3>
            {schedulingMode === 'once' && (
              <div className="flex flex-col gap-1">
                <label htmlFor={`${fieldId}-once-date`} className={fieldLabel}>Run date</label>
                <Input
                  id={`${fieldId}-once-date`}
                  type="date"
                  value={formData.startDate}
                  onChange={(event) => setFormData({ ...formData, startDate: event.target.value })}
                  onClick={(event) => safeShowPicker(event.currentTarget)}
                  min={todayInTimezone}
                  inputClassName={fieldControl}
                />
              </div>
            )}
            {schedulingMode === 'atRegularIntervals' && (
              <>
                <div className="flex flex-col gap-1">
                  <label htmlFor={`${fieldId}-interval`} className={fieldLabel}>Run every</label>
                  <Select
                    value={intervals.includes(formData.intervalMinutes ?? 0) ? String(formData.intervalMinutes) : ''}
                    disabled={!intervals.length}
                    onValueChange={(value) => setFormData({ ...formData, intervalMinutes: Number(value) })}
                  >
                    <SelectTrigger id={`${fieldId}-interval`} className={`w-full ${fieldControl}`}>
                      <SelectValue placeholder={minIntervalMinutes === null ? (intervalLimitError ? 'Interval limit unavailable' : 'Checking interval limit…') : 'Select an interval'} />
                    </SelectTrigger>
                    <SelectContent>
                      {intervals.map((minutes) => (
                        <SelectItem key={minutes} value={String(minutes)}>
                          {minutes} {minutes === 1 ? 'minute' : 'minutes'}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {intervalLimitError && (
                    <div className="flex flex-wrap items-center justify-between gap-1">
                      <InfoBox>Couldn’t load this workspace’s interval limit.</InfoBox>
                      <Button type="button" variant="outline" size="sm" onClick={() => setIntervalLimitAttempt((attempt) => attempt + 1)}>
                        Retry
                      </Button>
                    </div>
                  )}
                  {minIntervalMinutes !== null && !intervals.length && (
                    <InfoBox>This workspace requires more than an hour between runs. Choose another cadence.</InfoBox>
                  )}
                  {minIntervalMinutes !== null && minIntervalMinutes > 1 && intervals.length > 0 && (
                    <InfoBox>This workspace requires at least {minIntervalMinutes} minutes between runs.</InfoBox>
                  )}
                </div>
                <div className={timingPair}>
                  <div className="flex min-w-0 flex-col gap-1">
                    <label htmlFor={`${fieldId}-window-start`} className={fieldLabel}>Daily window start</label>
                    <Input
                      id={`${fieldId}-window-start`}
                      type="time"
                      value={formData.startTimeEveryDay ?? ''}
                      onChange={(event) => setFormData({ ...formData, startTimeEveryDay: event.target.value })}
                      onClick={(event) => safeShowPicker(event.currentTarget)}
                      step="300"
                      inputClassName={fieldControl}
                    />
                  </div>
                  <div className="flex min-w-0 flex-col gap-1">
                    <label htmlFor={`${fieldId}-window-end`} className={fieldLabel}>Daily window end</label>
                    <Input
                      id={`${fieldId}-window-end`}
                      type="time"
                      value={formData.endTimeEveryDay ?? ''}
                      onChange={(event) => setFormData({ ...formData, endTimeEveryDay: event.target.value })}
                      onClick={(event) => safeShowPicker(event.currentTarget)}
                      step="300"
                      inputClassName={fieldControl}
                    />
                  </div>
                </div>
                <p className="text-xs text-muted-foreground">
                  {formData.startTimeEveryDay && formData.endTimeEveryDay
                    ? 'The last run may be earlier than the window end.'
                    : 'Set both times to limit runs to a daily window.'}
                </p>
              </>
            )}
            {schedulingMode === 'daysOfTheWeek' && (
              <div className="flex flex-col gap-1">
                <span className={fieldLabel}>Run on</span>
                <DaysOfWeekSelector
                  value={formData.selectedDays ?? []}
                  onChange={(selectedDays) => setFormData({ ...formData, selectedDays })}
                />
              </div>
            )}
            {schedulingMode === 'atRegularIntervals' ? timezoneField : (
              <div className={timingPair}>
                <div className="flex min-w-0 flex-col gap-1">
                  <label htmlFor={`${fieldId}-run-time`} className={fieldLabel}>Run time</label>
                  <Input
                    id={`${fieldId}-run-time`}
                    type="time"
                    value={schedulingMode === 'once' ? formData.startTime : recurringTime}
                    onChange={(event) => changeRunTime(event.target.value)}
                    onClick={(event) => safeShowPicker(event.currentTarget)}
                    step="300"
                    min={schedulingMode === 'once' ? minStartTime : undefined}
                    inputClassName={fieldControl}
                  />
                </div>
                {timezoneField}
              </div>
            )}
            {schedulingMode === 'once' && minStartTime && (
              <InfoBox>Select a time at least 5 minutes ahead from now.</InfoBox>
            )}
          </section>

          <div>
            {schedulingMode !== 'once' && (
              <Collapsible className="border-t">
                <CollapsibleTrigger asChild>
                  <Button type="button" variant="ghost" className="group h-9 w-full justify-start px-0 text-sm">
                    <CalendarRange className="text-muted-foreground" />
                    Date range
                    <span className="ml-auto text-xs font-normal text-muted-foreground">Optional</span>
                    <ChevronDown className="text-muted-foreground group-data-[state=open]:rotate-180" />
                  </Button>
                </CollapsibleTrigger>
                <CollapsibleContent className="grid grid-cols-1 gap-2 px-1 pt-1 pb-3 min-[370px]:grid-cols-2">
                  <div className="flex min-w-0 flex-col gap-1">
                    <label htmlFor={`${fieldId}-range-start`} className={fieldLabel}>Start date</label>
                    <Input
                      id={`${fieldId}-range-start`}
                      type="date"
                      value={formData.startDate ?? ''}
                      onChange={(e) => setFormData({ ...formData, startDate: e.target.value })}
                      onClick={(e) => safeShowPicker(e.currentTarget)}
                      min={todayInTimezone}
                      inputClassName={fieldControl}
                    />
                  </div>
                  <div className="flex min-w-0 flex-col gap-1">
                    <label htmlFor={`${fieldId}-range-end`} className={fieldLabel}>End date</label>
                    <Input
                      id={`${fieldId}-range-end`}
                      type="date"
                      value={formData.endDate ?? ''}
                      onChange={(e) => setFormData({ ...formData, endDate: e.target.value })}
                      onClick={(e) => safeShowPicker(e.currentTarget)}
                      min={formData.startDate || todayInTimezone}
                      inputClassName={fieldControl}
                    />
                  </div>
                </CollapsibleContent>
              </Collapsible>
            )}
            <Collapsible className="border-t">
              <CollapsibleTrigger asChild>
                <Button type="button" variant="ghost" className="group h-9 w-full justify-start px-0 text-sm">
                  <ListFilter className="text-muted-foreground" />
                  Row filters
                  <span className="ml-auto text-xs font-normal text-muted-foreground">
                    {filterSummary}
                  </span>
                  <ChevronDown className="text-muted-foreground group-data-[state=open]:rotate-180" />
                </Button>
              </CollapsibleTrigger>
              <CollapsibleContent className="px-1 pt-1">
                <FilterBuilder
                  columns={tableColumns}
                  loading={loadingColumns}
                  tableId={tableId}
                  initialConditions={conditions}
                  initialOperator={filterOperator}
                  label="Row conditions"
                  onChange={(newConditions, newOperator) => {
                    setConditions(newConditions);
                    setFilterOperator(newOperator);
                  }}
                />
              </CollapsibleContent>
            </Collapsible>
          </div>
        </div>

        {!isChoosingCadence && (
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t px-3 py-2.5">
            <p className="flex min-w-0 flex-[1_1_9rem] items-start gap-1.5 text-xs text-muted-foreground" aria-live="polite">
              <Clock3 className="mt-px size-3.5 shrink-0" aria-hidden="true" />
              <span>{runSummary || 'Choose when to run'}</span>
            </p>
            <div className="ml-auto flex shrink-0 items-center gap-1">
              <Button type="button" variant="ghost" size="sm" onClick={close}>Cancel</Button>
              <Button type="button" size="sm" onClick={handleSave} disabled={!isFormValid()}>
                Save schedule
              </Button>
            </div>
          </div>
        )}
    </>
  );

  if (embedded) {
    return open ? (
      <div
        data-slot="schedule-editor"
        className="flex h-full min-h-0 flex-col overflow-hidden border-l bg-background motion-safe:in-[[data-slot=side-panel-dock]]:animate-in motion-safe:in-[[data-slot=side-panel-dock]]:fade-in-0 motion-safe:in-[[data-slot=side-panel-dock]]:slide-in-from-right-4 motion-safe:in-[[data-slot=side-panel-dock]]:duration-200"
      >
        {content}
      </div>
    ) : null;
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" showCloseButton={false} className="w-full max-w-[420px] gap-0 overflow-hidden p-0 sm:max-w-[420px]">
        {content}
      </SheetContent>
    </Sheet>
  );
};
