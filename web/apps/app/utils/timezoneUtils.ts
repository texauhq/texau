/**
 * Converts a wall-clock date/time in a specific timezone to UTC ISO string.
 *
 * This function correctly handles timezone conversion by using Intl.DateTimeFormat
 * to get the timezone offset for the specific date in the target timezone.
 *
 * @param dateStr - Date string in YYYY-MM-DD format
 * @param timeStr - Time string in HH:MM format (24-hour)
 * @param timezone - IANA timezone identifier (e.g., 'America/New_York')
 * @returns ISO string in UTC (e.g., '2026-01-22T13:04:00.000Z')
 *
 * Example:
 *   convertWallClockToUTC('2026-01-22', '08:04', 'America/New_York')
 *   Returns: '2026-01-22T13:04:00.000Z' (8:04 AM EST = 1:04 PM UTC)
 */
export function convertWallClockToUTCReliable(
  dateStr: string,
  timeStr: string,
  timezone: string
): string {
  const [year, month, day] = dateStr.split('-').map(Number);
  const [hours, minutes] = timeStr.split(':').map(Number);

  // Validate parsed values
  if (!Number.isFinite(year) || !Number.isFinite(month) || !Number.isFinite(day) ||
      !Number.isFinite(hours) || !Number.isFinite(minutes)) {
    throw new Error(`Invalid date or time format: ${dateStr} ${timeStr}`);
  }

  // Create a date at noon on the target day to avoid DST transition issues
  const tempDate = new Date(Date.UTC(year, month - 1, day, 12, 0, 0));

  // Get the timezone offset at this date
  const formatter = new Intl.DateTimeFormat('en-US', {
    timeZone: timezone,
    timeZoneName: 'longOffset',
  });

  const parts = formatter.formatToParts(tempDate);
  const tzName = parts.find(p => p.type === 'timeZoneName')?.value || '';

  // Parse the GMT offset (e.g., "GMT-05:00" or "GMT+05:30")
  let offsetMinutes = 0;
  const gmtMatch = tzName.match(/GMT([+-])(\d{2}):?(\d{2})?/);
  if (gmtMatch) {
    const sign = gmtMatch[1] === '-' ? -1 : 1;
    const offsetHours = parseInt(gmtMatch[2]);
    const offsetMins = gmtMatch[3] ? parseInt(gmtMatch[3]) : 0;
    offsetMinutes = sign * ((offsetHours * 60) + offsetMins);
  } else {
    // Fallback: try parsing without colon (e.g., "GMT-0500")
    const gmtMatchNoColon = tzName.match(/GMT([+-])(\d{4})/);
    if (gmtMatchNoColon) {
      const sign = gmtMatchNoColon[1] === '-' ? -1 : 1;
      const offsetValue = parseInt(gmtMatchNoColon[2]);
      offsetMinutes = sign * ((Math.floor(offsetValue / 100) * 60) + (offsetValue % 100));
    }
  }

  // The offsetMinutes represents how far ahead/behind the timezone is from UTC
  // For example, EST (GMT-05:00) has offsetMinutes = -300
  // To convert from local time to UTC, we need to SUBTRACT the offset
  // So 8:04 AM EST = 8:04 AM - (-5 hours) = 13:04 UTC

  // Create the UTC time
  const utcTime = Date.UTC(year, month - 1, day, hours, minutes, 0) - (offsetMinutes * 60 * 1000);

  return new Date(utcTime).toISOString();
}

/**
 * Converts a UTC ISO string to wall-clock date/time in a specific timezone.
 * This is the reverse of convertWallClockToUTCReliable.
 *
 * @param utcIsoString - ISO string in UTC (e.g., '2026-01-27T08:13:00.000Z')
 * @param timezone - IANA timezone identifier (e.g., 'Asia/Kolkata')
 * @returns Object with dateStr (YYYY-MM-DD) and timeStr (HH:MM) in the target timezone
 *
 * Example:
 *   convertUTCToWallClock('2026-01-27T08:13:00.000Z', 'Asia/Kolkata')
 *   Returns: { dateStr: '2026-01-27', timeStr: '13:43' } (8:13 AM UTC = 1:43 PM IST)
 */
export function convertUTCToWallClock(
  utcIsoString: string,
  timezone: string
): { dateStr: string; timeStr: string } {
  try {
    const utcDate = new Date(utcIsoString);
    
    // Format date in target timezone (YYYY-MM-DD)
    const dateFormatter = new Intl.DateTimeFormat('en-CA', {
      timeZone: timezone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    });
    const dateStr = dateFormatter.format(utcDate);
    
    // Format time in target timezone (HH:MM)
    const timeFormatter = new Intl.DateTimeFormat('en-GB', {
      timeZone: timezone,
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    });
    const timeStr = timeFormatter.format(utcDate);
    
    return { dateStr, timeStr };
  } catch (error) {
    // Fallback: return UTC values if conversion fails
    const date = new Date(utcIsoString);
    const dateStr = date.toISOString().split('T')[0];
    const timeStr = `${date.getUTCHours().toString().padStart(2, '0')}:${date.getUTCMinutes().toString().padStart(2, '0')}`;
    return { dateStr, timeStr };
  }
}

/**
 * Converts a date-only string (YYYY-MM-DD) to UTC ISO at start of that day in the given timezone.
 */
export function dateToUTCStart(dateStr: string, timezone: string): string {
  return convertWallClockToUTCReliable(dateStr, '00:00', timezone);
}

/**
 * Converts a date-only string (YYYY-MM-DD) to UTC ISO at end of that day (23:59) in the given timezone.
 */
export function dateToUTCEnd(dateStr: string, timezone: string): string {
  return convertWallClockToUTCReliable(dateStr, '23:59', timezone);
}

/**
 * UTC bounds for a recurring schedule's start and end dates (YYYY-MM-DD wall dates).
 * With a daily time window the bounds sit at the window times (the edit form reads
 * the window back from them); otherwise at the start and end of the day.
 */
export function scheduleDateRange(
  dates: { startDate?: string; endDate?: string; startTimeEveryDay?: string; endTimeEveryDay?: string },
  timezone: string,
): { startDate?: string; endDate?: string } {
  const windowStart = dates.startTimeEveryDay?.trim();
  const windowEnd = dates.endTimeEveryDay?.trim();
  const hasWindow = Boolean(windowStart && windowEnd);
  // A window that passes midnight (22:00-02:00) ends the day after the end date.
  const endDay = (d: string) =>
    hasWindow && windowEnd! < windowStart! ? new Date(Date.parse(`${d}T00:00:00Z`) + 86_400_000).toISOString().slice(0, 10) : d;
  return {
    startDate: dates.startDate
      ? hasWindow
        ? convertWallClockToUTCReliable(dates.startDate, windowStart!, timezone)
        : dateToUTCStart(dates.startDate, timezone)
      : undefined,
    endDate: dates.endDate
      ? hasWindow
        ? convertWallClockToUTCReliable(endDay(dates.endDate), windowEnd!, timezone)
        : dateToUTCEnd(dates.endDate, timezone)
      : undefined,
  };
}

/**
 * Converts a local time (HH:MM format) in a specific timezone to UTC time (HH:MM format).
 * This is used for generating UTC-based cron expressions.
 *
 * IMPORTANT: This function handles date boundary shifts. For example:
 * - 12:00 AM IST (UTC+5:30) = 18:30 UTC (previous day)
 * - The function returns "18:30" and the caller is responsible for using this UTC time
 *
 * @param localTimeStr - Time string in HH:MM format (24-hour) in the local timezone
 * @param timezone - IANA timezone identifier (e.g., 'Asia/Kolkata')
 * @param dateRef - Optional reference date string (YYYY-MM-DD) to use for conversion.
 *                  If not provided, uses today's date in the target timezone.
 *                  This is important for DST handling.
 * @returns UTC time string in HH:MM format (24-hour)
 *
 * Example:
 *   convertLocalTimeToUTC('00:00', 'Asia/Kolkata', '2026-02-12')
 *   Returns: '18:30' (midnight IST = 6:30 PM UTC previous day)
 */
export function convertLocalTimeToUTC(
  localTimeStr: string,
  timezone: string,
  dateRef?: string
): string {
  try {
    // Get reference date in the target timezone (or use today if not provided)
    const refDate = dateRef || getTodayInTimezone(timezone);

    // Convert to full UTC ISO string using existing reliable conversion
    const utcIsoString = convertWallClockToUTCReliable(refDate, localTimeStr, timezone);

    // Extract the UTC time portion
    const utcDate = new Date(utcIsoString);
    const utcHours = utcDate.getUTCHours();
    const utcMinutes = utcDate.getUTCMinutes();

    return `${String(utcHours).padStart(2, '0')}:${String(utcMinutes).padStart(2, '0')}`;
  } catch (error) {
    // Fallback: return local time if conversion fails
    console.warn('Failed to convert local time to UTC:', error);
    return localTimeStr;
  }
}

/**
 * Gets the current date in the specified timezone formatted as YYYY-MM-DD.
 * This is a helper function used by convertLocalTimeToUTC.
 */
export function getTodayInTimezone(timezone: string): string {
  try {
    const now = new Date();
    const formatter = new Intl.DateTimeFormat('en-CA', {
      timeZone: timezone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    });
    return formatter.format(now);
  } catch {
    // Fallback to local date if timezone is invalid
    return new Date().toISOString().split('T')[0];
  }
}
