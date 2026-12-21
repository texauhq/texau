'use client';
import { AssetIcon } from '@/components/AssetIcon';
import React, { useCallback, useEffect, useRef, useState } from 'react'
import { ArrowRight, ChevronLeft, ChevronRight } from 'lucide-react';

interface ShowProviderSequenceProps {
    providerSequence: Array<{
        actionId: string;
        actionName: string;
        iconUrl?: string;
        sequenceOrder: number;
        packageName: string;
    }>
}

const SCROLL_AMOUNT = 240;

const ShowProviderSequence = ({ providerSequence }: ShowProviderSequenceProps) => {
    const scrollRef = useRef<HTMLDivElement>(null);
    const [canScrollLeft, setCanScrollLeft] = useState(false);
    const [canScrollRight, setCanScrollRight] = useState(false);

    const updateScrollState = useCallback(() => {
        const el = scrollRef.current;
        if (!el) return;
        const { scrollLeft, scrollWidth, clientWidth } = el;
        const tolerance = 2;
        setCanScrollLeft(scrollLeft > tolerance);
        setCanScrollRight(scrollLeft + clientWidth < scrollWidth - tolerance);
    }, []);

    useEffect(() => {
        const el = scrollRef.current;
        if (!el) return;
        // Reset scroll position when the provider sequence changes so scroll state stays in sync.
        el.scrollLeft = 0;
        updateScrollState();
        const ro = new ResizeObserver(updateScrollState);
        ro.observe(el);
        return () => ro.disconnect();
    }, [providerSequence, updateScrollState]);

    const scroll = useCallback((direction: 'left' | 'right') => {
        scrollRef.current?.scrollBy({
            left: direction === 'left' ? -SCROLL_AMOUNT : SCROLL_AMOUNT,
            behavior: 'smooth',
        });
    }, []);

    if (!Array.isArray(providerSequence) || providerSequence.length === 0) {
        return null;
    }

    const sorted = [...providerSequence].sort(
        (a, b) => (a.sequenceOrder ?? 0) - (b.sequenceOrder ?? 0)
    );

    return (
        <div className="space-y-2 border border-border rounded-lg p-4">
            <h3 className="font-semibold text-base text-foreground ">Action Sequence</h3>
            <div className="relative">
                {/* Edge fades */}
                {canScrollLeft && (
                    <div
                        className="absolute left-0 top-0 bottom-0 w-12 bg-linear-to-r from-background to-transparent pointer-events-none z-1 rounded-l-lg"
                        aria-hidden
                    />
                )}
                {canScrollRight && (
                    <div
                        className="absolute right-0 top-0 bottom-0 w-12 bg-linear-to-l from-background to-transparent pointer-events-none z-1 rounded-r-lg"
                        aria-hidden
                    />
                )}
                {/* Chevrons */}
                {canScrollLeft && (
                    <button
                        type="button"
                        onClick={() => scroll('left')}
                        className="absolute left-0 top-1/2 -translate-y-1/2 z-10 w-8 h-8 flex items-center justify-center rounded-full bg-card/90 hover:bg-card border border-border shadow-sm text-muted-foreground hover:text-foreground transition-colors"
                        aria-label="Scroll left"
                    >
                        <ChevronLeft className="w-5 h-5" />
                    </button>
                )}
                {canScrollRight && (
                    <button
                        type="button"
                        onClick={() => scroll('right')}
                        className="absolute right-0 top-1/2 -translate-y-1/2 z-10 w-8 h-8 flex items-center justify-center rounded-full bg-card/90 hover:bg-card border border-border shadow-sm text-muted-foreground hover:text-foreground transition-colors"
                        aria-label="Scroll right"
                    >
                        <ChevronRight className="w-5 h-5" />
                    </button>
                )}
                <div
                    ref={scrollRef}
                    onScroll={updateScrollState}
                    className="flex items-start justify-between gap-4 overflow-x-auto"
                >
                    {sorted.map((provider, idx) => (
                        <React.Fragment key={provider.actionId}>
                            <div className="flex flex-col items-center shrink-0 min-w-0">
                                <div className="w-12 h-12 shrink-0 bg-card border border-border rounded-lg flex items-center justify-center shadow-sm overflow-hidden">
                                    <AssetIcon
                                        src={provider.iconUrl}
                                        alt={provider.actionName}
                                        className="w-8 h-8 object-contain"
                                        fallback={
                                            <img
                                                src="/texau_onlylogo.png"
                                                alt={provider.actionName}
                                                className="w-8 h-8 object-contain"
                                            />
                                        }
                                    />
                                </div>
                                <span className="mt-2 text-xs text-center font-light text-foreground w-28 wrap-break-word leading-tight">
                                    {provider.packageName}
                                </span>
                            </div>
                            {idx !== sorted.length - 1 && (
                                <div className="flex items-center self-stretch justify-center shrink-0 w-8">
                                    <ArrowRight className="w-8 h-6 text-muted-foreground shrink-0" />
                                </div>
                            )}
                        </React.Fragment>
                    ))}
                </div>
            </div>
        </div>
    );
}

export default ShowProviderSequence