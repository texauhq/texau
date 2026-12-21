import { expect, test } from "vitest";
import { scheduleDateRange } from "./timezoneUtils";

const tz = "America/New_York"; // UTC-5 in December

test("without a window the range covers the whole start and end days", () => {
  expect(scheduleDateRange({ startDate: "2026-12-10", endDate: "2026-12-20" }, tz)).toEqual({
    startDate: "2026-12-10T05:00:00.000Z",
    endDate: "2026-12-21T04:59:00.000Z",
  });
});

test("a window bounds the range by its start and end times", () => {
  expect(
    scheduleDateRange(
      { startDate: "2026-12-10", endDate: "2026-12-20", startTimeEveryDay: "09:00", endTimeEveryDay: "17:00" },
      tz,
    ),
  ).toEqual({ startDate: "2026-12-10T14:00:00.000Z", endDate: "2026-12-20T22:00:00.000Z" });
});

test("a window that passes midnight keeps the night that starts on the end date", () => {
  expect(
    scheduleDateRange(
      { startDate: "2026-12-10", endDate: "2026-12-20", startTimeEveryDay: "22:00", endTimeEveryDay: "02:00" },
      tz,
    ).endDate,
  ).toBe("2026-12-21T07:00:00.000Z");
});

test("missing dates stay unset", () => {
  expect(scheduleDateRange({}, tz)).toEqual({ startDate: undefined, endDate: undefined });
});
