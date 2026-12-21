import { expect, test, vi } from "vitest";
import { buildCronForInterval, withCronTimezone } from "@/utils/cronUtils";
import { inferUiSchedulingFromCron, allowedIntervals, suggestScheduleName } from "./EditSchedulerModal";

vi.mock("@/env", () => ({ env: { NEXT_PUBLIC_API_URL: "http://localhost:8080/api/v1" } }));

// The edit form must read back exactly what it saved (S3 + S4).
test("a zoned window that passes midnight reads back as the window the user picked", () => {
  const cron = withCronTimezone(buildCronForInterval(30, 22, 0, 2, 0), "Asia/Kolkata");
  expect(cron).toBe("CRON_TZ=Asia/Kolkata */30 22-23,0-2 * * *");

  const ui = inferUiSchedulingFromCron(cron, "Asia/Kolkata", "America/New_York", "2026-12-10");
  expect(ui).toMatchObject({ schedulingMode: "atRegularIntervals", intervalMinutes: 30, startTimeEveryDay: "22:00" });
  expect(ui.endTimeEveryDay?.startsWith("02:")).toBe(true);
});

test("a legacy UTC cron is still converted to the display timezone", () => {
  // 14:00-22:00 UTC is 09:00-17:00 in New York in December.
  const ui = inferUiSchedulingFromCron("0 14-22 * * *", "UTC", "America/New_York", "2026-12-10");
  expect(ui).toMatchObject({ startTimeEveryDay: "09:00" });
  expect(ui.endTimeEveryDay?.startsWith("17:")).toBe(true);
});

test("regular intervals respect the plan minimum including across the hour", () => {
  expect(allowedIntervals(30)).toEqual([30, 60]);
  expect(allowedIntervals(15)).toContain(45);
  expect(allowedIntervals(15)).not.toContain(46);
  // */16 runs at :48 and again at :00, a 12-minute gap.
  expect(allowedIntervals(15)).toEqual([15, 20, 21, 22, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 60]);
  expect(allowedIntervals(5)).not.toContain(7);
  // 30/45 runs once an hour at :30, so the start minute does not shorten the gap.
  expect(allowedIntervals(30, 30)).toEqual([30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60]);
  // A window inside one hour never wraps, so only the plan minimum applies.
  expect(allowedIntervals(15, 0, true)).toContain(16);
  expect(allowedIntervals(1)).toHaveLength(60);
  expect(allowedIntervals(61)).toEqual([]);
});

test("schedule names use the actual table and its local run time", () => {
  expect(suggestScheduleName("Invoices", { schedulingMode: "once", startDate: "2026-12-17", startTime: "14:30" }))
    .toBe("Invoices - 2026-12-17 at 14:30");
  expect(suggestScheduleName("Stock", { schedulingMode: "everyDay", runAtHour: 3, runAtMinute: 5, runAtPeriod: "pm" }))
    .toBe("Stock - Daily at 15:05");
  expect(suggestScheduleName("Reviews", { schedulingMode: "daysOfTheWeek", selectedDays: ["5", "1"], runAtHour: 9 }))
    .toBe("Reviews - Mon, Fri at 09:00");
  expect(suggestScheduleName("Table 1", { schedulingMode: "atRegularIntervals", intervalMinutes: 15 }))
    .toBe("Table 1 - Every 15 minutes");
  expect(suggestScheduleName("  ", {})).toBe("");
});
