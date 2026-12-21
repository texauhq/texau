import { expect, test } from "vitest";
import {
  buildCronForInterval,
  cronFields,
  cronTimezone,
  getScheduleModeLabel,
  withCronTimezone,
} from "./cronUtils";

test("a window that passes midnight splits into two hour ranges", () => {
  expect(buildCronForInterval(30, 22, 0, 2, 0)).toBe("*/30 22-23,0-2 * * *");
  expect(buildCronForInterval(15, 23, 0, 0, 45)).toBe("*/15 23,0 * * *");
});

test("an hourly window that passes midnight is a valid cron", () => {
  // Was "0 17-1 * * *", which the backend rejects.
  expect(buildCronForInterval(60, 17, 0, 1, 0)).toBe("0 17-23,0-1 * * *");
});

test("windows inside one day are unchanged", () => {
  expect(buildCronForInterval(30, 9, 0, 17, 0)).toBe("*/30 9-17 * * *");
  expect(buildCronForInterval(20, 9, 10, 17, 0)).toBe("10/20 9-16 * * *");
  expect(buildCronForInterval(5, 9, 0, 9, 30)).toBe("0-30/5 9 * * *");
  expect(buildCronForInterval(60, 9, 30, 17, 30)).toBe("30 9-17 * * *");
});

test("intervals a 5-field cron can't express are rejected", () => {
  expect(buildCronForInterval(90, 9, 0, 17, 0)).toBe("");
  expect(buildCronForInterval(0, 9, 0, 17, 0)).toBe("");
});

test("zoned crons round-trip through the field helpers", () => {
  const cron = withCronTimezone("0 9 * * 1,2", "America/New_York");
  expect(cron).toBe("CRON_TZ=America/New_York 0 9 * * 1,2");
  expect(cronTimezone(cron)).toBe("America/New_York");
  expect(cronFields(cron)).toEqual(["0", "9", "*", "*", "1,2"]);
  expect(cronTimezone("0 9 * * *")).toBeUndefined();
  expect(cronFields("0 9 * * *")).toEqual(["0", "9", "*", "*", "*"]);
});

test("mode labels ignore the zone prefix", () => {
  expect(getScheduleModeLabel("interval", "CRON_TZ=Asia/Kolkata 0 9 * * 1")).toBe("Days of week");
  expect(getScheduleModeLabel("interval", "CRON_TZ=Asia/Kolkata 0 9 * * *")).toBe("Every day");
  expect(getScheduleModeLabel("interval", "CRON_TZ=Asia/Kolkata */15 9-17 * * *")).toBe("Regular intervals");
  expect(getScheduleModeLabel("interval", "CRON_TZ=Asia/Kolkata 0 * * * *")).toBe("Regular intervals");
});
