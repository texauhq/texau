"use client";

import { useEffect, useState } from "react";
import { Star } from "lucide-react";
import { Button } from "@repo/design-system/components/ui/button";
import { toast } from "@repo/design-system/components/ui/sonner";

const FAVORITES_KEY = "texau.enrichment.favorites";

function readFavoriteKeys(): string[] {
    try {
        const saved: unknown = JSON.parse(window.localStorage.getItem(FAVORITES_KEY) ?? "[]");
        return Array.isArray(saved) ? saved.filter((key): key is string => typeof key === "string") : [];
    } catch {
        return [];
    }
}

export function useActionFavorites() {
    const [favoriteKeys, setFavoriteKeys] = useState<string[]>([]);

    useEffect(() => {
        setFavoriteKeys(readFavoriteKeys());
        const sync = (event: Event) => setFavoriteKeys((event as CustomEvent<string[]>).detail);
        const syncStorage = (event: StorageEvent) => {
            if (event.key === FAVORITES_KEY || event.key === null) setFavoriteKeys(readFavoriteKeys());
        };
        window.addEventListener(FAVORITES_KEY, sync);
        window.addEventListener("storage", syncStorage);
        return () => {
            window.removeEventListener(FAVORITES_KEY, sync);
            window.removeEventListener("storage", syncStorage);
        };
    }, []);

    function toggleFavorite(actionKey: string, actionId?: string) {
        const favorited = favoriteKeys.some(key => key === actionKey || key === actionId);
        const next = favorited
            ? favoriteKeys.filter(key => key !== actionKey && key !== actionId)
            : [...favoriteKeys, actionKey];
        try {
            window.localStorage.setItem(FAVORITES_KEY, JSON.stringify(next));
        } catch {
            // Keep both pickers synchronized even when storage is unavailable.
        }
        window.dispatchEvent(new CustomEvent(FAVORITES_KEY, { detail: next }));
        toast.success(favorited ? "Removed from favorites" : "Added to favorites");
    }

    return { favoriteKeys, toggleFavorite };
}

export function ActionFavoriteButton({ actionKey, actionId, favorites }: {
    actionKey?: string;
    actionId?: string;
    favorites: ReturnType<typeof useActionFavorites>;
}) {
    const key = actionKey || actionId;
    const favorited = favorites.favoriteKeys.some(saved => saved === key || saved === actionId);
    return (
        <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="relative z-10 size-6 shrink-0"
            aria-pressed={favorited}
            aria-label={favorited ? "Remove from favorites" : "Add to favorites"}
            disabled={!key}
            onClick={() => { if (key) favorites.toggleFavorite(key, actionId); }}
        >
            <Star aria-hidden="true" className={favorited ? "size-4 fill-warning text-warning" : "size-4 text-muted-foreground"} />
        </Button>
    );
}
