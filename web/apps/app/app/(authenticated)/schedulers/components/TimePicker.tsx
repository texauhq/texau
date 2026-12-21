'use client';

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import type React from 'react';

const HOUR_OPTIONS = Array.from({ length: 12 }, (_, i) => i + 1);
const MINUTE_OPTIONS = Array.from({ length: 12 }, (_, i) =>
  String(i * 5).padStart(2, '0')
);

export interface TimePickerValue {
  hour: number;
  minute: number;
  period: 'am' | 'pm';
}

interface TimePickerProps {
  value: TimePickerValue;
  onChange: (value: TimePickerValue) => void;
  disabled?: boolean;
  className?: string;
  'data-testid'?: string;
}

export const TimePicker: React.FC<TimePickerProps> = ({
  value,
  onChange,
  disabled = false,
  className = '',
}) => {
  const hourStr = String(value.hour);
  const minuteOptions = [0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55];
  const normalizedMinute = minuteOptions.includes(value.minute)
    ? value.minute
    : minuteOptions[Math.min(Math.round(value.minute / 5), minuteOptions.length - 1)];
  const minuteStr = String(normalizedMinute).padStart(2, '0');

  return (
    <div
      className={`flex items-center gap-1 ${className}`}
      data-testid="time-picker"
    >
      <Select
        value={hourStr}
        onValueChange={(v) =>
          onChange({ ...value, hour: parseInt(v, 10) })
        }
        disabled={disabled}
      >
        <SelectTrigger className="h-auto w-16 rounded-lg border-border bg-card px-2 py-1">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {HOUR_OPTIONS.map((h) => (
            <SelectItem key={h} value={String(h)}>
              {h}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select
        value={minuteStr}
        onValueChange={(v) =>
          onChange({ ...value, minute: parseInt(v, 10) })
        }
        disabled={disabled}
      >
        <SelectTrigger className="h-auto w-16 rounded-lg border-border bg-card px-2 py-1">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {MINUTE_OPTIONS.map((m) => (
            <SelectItem key={m} value={m}>
              {m}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select
        value={value.period}
        onValueChange={(v: 'am' | 'pm') =>
          onChange({ ...value, period: v })
        }
        disabled={disabled}
      >
        <SelectTrigger className="h-auto w-16 rounded-lg border-border bg-card px-2 py-1">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="am">am</SelectItem>
          <SelectItem value="pm">pm</SelectItem>
        </SelectContent>
      </Select>
    </div>
  );
};

/** Convert 12h + period to 24h hour (0-23) */
export function to24h(hour: number, period: 'am' | 'pm'): number {
  if (period === 'am') {
    return hour === 12 ? 0 : hour;
  }
  return hour === 12 ? 12 : hour + 12;
}

/** Convert 24h hour to 12h + period */
export function to12h(hour24: number): { hour: number; period: 'am' | 'pm' } {
  if (hour24 === 0) return { hour: 12, period: 'am' };
  if (hour24 < 12) return { hour: hour24, period: 'am' };
  if (hour24 === 12) return { hour: 12, period: 'pm' };
  return { hour: hour24 - 12, period: 'pm' };
}
