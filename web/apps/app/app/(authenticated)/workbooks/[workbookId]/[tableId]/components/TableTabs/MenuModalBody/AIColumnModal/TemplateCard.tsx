'use client';

import { useBillingEnabled } from '@/providers/CapabilitiesProvider';

import React from 'react';
import { Sparkles, Star, Coins } from 'lucide-react';
import type { Prompt } from '@/services/types';
import { ExpandableText } from '@/app/(authenticated)/globalTemplates/components/ExpandableText';

interface TemplateCardProps {
  prompt: Prompt;
  onUse: (prompt: Prompt) => void;
  onToggleFavorite: (promptId: string) => void;
}

export const TemplateCard: React.FC<TemplateCardProps> = ({
  prompt,
  onUse,
  onToggleFavorite,
}) => {
  const billing = useBillingEnabled();
  const handleFavoriteClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    onToggleFavorite(prompt.id);
  };

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={() => onUse(prompt)}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onUse(prompt);
        }
      }}
      className="group flex w-full cursor-pointer items-start gap-3 rounded-lg border bg-card px-3 py-2.5 text-left transition-all duration-150 hover:bg-accent hover:border-border/80 active:scale-[0.99] focus-visible:outline-none"
    >
      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-accent">
        <Sparkles className="h-4 w-4 text-primary" />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <div className="flex items-center gap-2">
          <span className="truncate text-sm font-medium leading-tight">{prompt.name}</span>
          {billing && prompt.creditCostEstimate !== undefined && prompt.creditCostEstimate !== null && (
            <span
              className={`flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${
                prompt.creditCostEstimate > 0
                  ? 'bg-warning/10 text-warning ring-warning/24'
                  : 'bg-success/10 text-success ring-success/24'
              }`}
            >
              {prompt.creditCostEstimate > 0 && <Coins className="h-3 w-3" />}
              {prompt.creditCostEstimate > 0 ? `${prompt.creditCostEstimate}/row` : 'Free'}
            </span>
          )}
        </div>
        <ExpandableText maxLines={2} className="text-muted-foreground text-xs leading-snug">
          {prompt.description || 'No description'}
        </ExpandableText>
      </div>
      <button
        type="button"
        onClick={handleFavoriteClick}
        className="shrink-0 rounded-md p-1 transition-colors hover:bg-background"
        aria-label={prompt.isFavorite ? 'Remove from favorites' : 'Add to favorites'}
      >
        <Star
          className={`h-4 w-4 transition-colors ${
            prompt.isFavorite
              ? 'fill-warning text-warning'
              : 'text-muted-foreground hover:text-primary/80'
          }`}
        />
      </button>
    </div>
  );
};
