import type { Template } from "@/services/types";
import { TemplateCard } from "./TemplateCard";

interface TemplateGridProps {
    templates: Template[];
    favorites: Set<string>;
    onToggleFavorite: (id: string) => void;
    formatNumber: (num: number) => string;
    /** Use compact grid with smaller cards (for workspace/favorites) */
    compact?: boolean;
}

export function TemplateGrid({ templates, favorites, onToggleFavorite, formatNumber, compact = false }: TemplateGridProps) {

    return (
        <div className={compact
            ? 'columns-1 lg:columns-2 xl:columns-3 gap-4'
            : 'columns-1 md:columns-2 xl:columns-3 gap-4'
        }>
            {templates.map((template) => (
                <div key={template.id} className="break-inside-avoid mb-4">
                    <TemplateCard
                        template={template}
                        isFavorite={favorites.has(template.id)}
                        onToggleFavorite={onToggleFavorite}
                        formatNumber={formatNumber}
                        forceCompact={compact}
                    />
                </div>
            ))}
        </div>
    );
}