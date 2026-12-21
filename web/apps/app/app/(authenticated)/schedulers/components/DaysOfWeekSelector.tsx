'use client';

import type React from 'react';

/** Cron day-of-week: 0=Sunday, 1=Monday, ..., 6=Saturday */
export const DAYS = [
  { value: '0', label: 'Sun', name: 'Sunday' },
  { value: '1', label: 'Mon', name: 'Monday' },
  { value: '2', label: 'Tue', name: 'Tuesday' },
  { value: '3', label: 'Wed', name: 'Wednesday' },
  { value: '4', label: 'Thu', name: 'Thursday' },
  { value: '5', label: 'Fri', name: 'Friday' },
  { value: '6', label: 'Sat', name: 'Saturday' },
] as const;

const weekDays = [...DAYS.slice(1), DAYS[0]];

interface DaysOfWeekSelectorProps {
  value: string[];
  onChange: (value: string[]) => void;
  disabled?: boolean;
  className?: string;
}

export const DaysOfWeekSelector: React.FC<DaysOfWeekSelectorProps> = ({
  value,
  onChange,
  disabled = false,
  className = '',
}) => {
  const selectedSet = new Set(value);

  const toggle = (day: string) => {
    if (disabled) return;
    if (selectedSet.has(day)) {
      onChange(value.filter((d) => d !== day));
    } else {
      onChange([...value, day].sort((a, b) => parseInt(a, 10) - parseInt(b, 10)));
    }
  };

  return (
    <div
      role="group"
      aria-label="Days of the week"
      className={`grid grid-cols-7 gap-1 ${className}`}
      data-testid="days-of-week-selector"
    >
      {weekDays.map(({ value: dayValue, name }) => {
        const isSelected = selectedSet.has(dayValue);
        return (
          <button
            key={dayValue}
            type="button"
            onClick={() => toggle(dayValue)}
            disabled={disabled}
            aria-label={name}
            aria-pressed={isSelected}
            className="h-8 min-w-0 rounded-md border border-border bg-card text-xs font-medium transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60 aria-pressed:border-running/25 aria-pressed:bg-running-soft aria-pressed:text-running"
          >
            {name[0]}
          </button>
        );
      })}
    </div>
  );
};
