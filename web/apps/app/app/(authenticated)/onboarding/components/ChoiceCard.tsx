'use client';

import React from 'react';
import { cn } from '@repo/design-system/lib/utils';
import { LucideIcon } from 'lucide-react';

type ChoiceCardProperties = {
  readonly title: string;
  readonly description: string;
  readonly icon: LucideIcon;
  readonly isSelected: boolean;
  readonly onClick: () => void;
  readonly iconColor: string;
};

export const ChoiceCard = ({
  title,
  description,
  icon: Icon,
  isSelected,
  onClick,
  iconColor,
}: ChoiceCardProperties) => {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'relative flex items-start gap-3 rounded-lg border p-6 text-left transition-all',
        'focus:outline-none focus:ring-2 focus:ring-offset-2',
        isSelected
          ? 'border-success bg-success/50 shadow-sm focus:ring-success'
          : 'border-border bg-background hover:border-input focus:ring-border'
      )}
    >
      <div className={cn('flex h-6 w-6 shrink-0 items-center justify-center', iconColor)}>
        <Icon className="h-6 w-6" />
      </div>
      <div className="flex-1">
        <h3 className="text-base font-semibold text-foreground">{title}</h3>
        <p className="mt-1.5 text-sm font-normal text-muted-foreground leading-relaxed">
          {description}
        </p>
      </div>
    </button>
  );
};

