import { AssetIcon } from '@/components/AssetIcon';
import type { Template } from "@/services/types";
import { useTemplateApi } from "@/services/useTemplateApi";
import { getWorkspaceFromStorage } from "@/utils/workspace";
import { Badge } from "@repo/design-system/components/ui/badge";
import { Button } from "@repo/design-system/components/ui/button";
import { Card, CardContent } from "@repo/design-system/components/ui/card";
import { useBillingEnabled } from "@/providers/CapabilitiesProvider";
import { TexAuLogo } from "@repo/design-system/components/ui/TexAuLogo";
import { BadgeCheck, Building2, Clock, Code, Eye, Globe, Loader2, Mail, Search, Sigma, Sparkles, Star, User, Webhook, Zap, type LucideIcon } from "lucide-react";
import Image from "next/image";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { INTEGRATION_ICON_URLS } from "@/constants/integrations";
import { getBadgeStyles, toTitleCase } from "../utils";
import { ExpandableText } from "./ExpandableText";

/** Common text styles */
const textStyles = {
    title: "font-normal text-foreground",
    description: "font-light text-muted-foreground",
    muted: "text-muted-foreground",
};


interface TemplateCardProps {
    template: Template;
    isFavorite: boolean;
    onToggleFavorite: (id: string) => void;
    formatNumber: (num: number) => string;
    /** Force compact card style regardless of isSystemTemplate */
    forceCompact?: boolean;
}

/** Safely parse metadata if it's a JSON string, otherwise return as-is */
function parseMetadata(metadata: unknown): Record<string, unknown> | null {
    if (!metadata) return null;
    if (typeof metadata === "object" && metadata !== null) return metadata as Record<string, unknown>;
    if (typeof metadata === "string") {
        try {
            return JSON.parse(metadata) as Record<string, unknown>;
        } catch {
            return null;
        }
    }
    return null;
}

/** Extract workflow steps from metadata */
function getWorkflowSteps(metadata: unknown): string[] {
    const parsed = parseMetadata(metadata);
    if (!parsed) return [];

    const steps = parsed.steps;
    if (!steps) return [];

    if (typeof steps === "string") {
        // Split by newline and filter out empty strings
        return steps.split("\n").map(s => s.trim()).filter(Boolean);
    }

    if (Array.isArray(steps)) {
        return steps.map(s => String(s)).filter(Boolean);
    }

    return [];
}

/** Extract tags from metadata */
function getTagsFromMetadata(metadata: unknown): string[] {
    const parsed = parseMetadata(metadata);
    if (!parsed) return [];

    const tags = parsed.tags;
    if (!tags) return [];

    if (Array.isArray(tags)) {
        return tags.map(s => String(s)).filter(Boolean);
    }

    return [];
}

/** Get tag color based on predefined mapping - Figma style */
function getTagColor(): { bg: string; text: string } {
    // All non-Official tags are now grey
    return { bg: "var(--muted)", text: "var(--muted-foreground)" };
}

const actionIcons: Partial<Record<string, LucideIcon>> = {
    "TexAu Enrich Profile": User,
    "TexAu Enrich Company": Building2,
    "TexAu Email Finder": Mail,
    "TexAu Verify Email": BadgeCheck,
    "TexAu Web Scrape": Code,
    AI: Sparkles,
    Formula: Sigma,
    "Clean Domain": Globe,
    "Discover Website": Search,
    "AI Ark Lead Search": Search,
    "RB2B Webhook": Webhook,
};

export function getAvatar(template: Template) {
    if (template.isSystemTemplate) {
        return (
            <svg
                width="24"
                height="24"
                viewBox="0 0 45 44"
                fill="none"
                xmlns="http://www.w3.org/2000/svg"
                role="img"
                aria-label="TexAu Official Logo"
                className="shrink-0"
            >
                <title>TexAu Official Logo</title>
                {/* simplified/kept original svg paths */}
                <path
                    fillRule="evenodd"
                    clipRule="evenodd"
                    d="M22.4199 13.28C23.1099 13.28 23.6699 13.81 23.6699 14.45V22.48C23.6699 23.13 23.1099 23.65 22.4199 23.65C21.7299 23.65 21.1699 23.12 21.1699 22.48V14.45C21.1699 13.8 21.7299 13.28 22.4199 13.28Z"
                    fill="var(--primary)"
                />
            </svg>
        );
    }

    if (template.createdBy?.avatarUrl) {
        return (
            <Image
                src={template.createdBy.avatarUrl}
                alt={`${template.createdBy.firstName ?? ""} ${template.createdBy.lastName ?? ""} avatar`}
                className="h-full w-full rounded-full object-cover"
                width={32}
                height={32}
                loading="lazy"
            />
        );
    }

    if (template.createdBy) {
        const first = template.createdBy.firstName?.[0] ?? "";
        const last = template.createdBy.lastName?.[0] ?? "";
        return (
            <span className="font-medium font-sans text-muted-foreground text-xs" aria-label="User initials">
                {first}
                {last}
            </span>
        );
    }

    return <User className="h-4 w-4 text-muted-foreground" aria-label="Default user icon" />;
}

export function TemplateCard({
    template,
    isFavorite,
    onToggleFavorite,
    formatNumber,
    forceCompact = false,
}: TemplateCardProps) {
    const router = useRouter();
    const billing = useBillingEnabled();
    const { cloneTemplate } = useTemplateApi();
    const [isCloning, setIsCloning] = useState(false);
    const workflowSteps = getWorkflowSteps(template.metadata);
    const metadataTags = getTagsFromMetadata(template.metadata);

    // Parse metadata once to use for integrations
    const parsedMetadata = parseMetadata(template.metadata);
    const integrations = parsedMetadata?.integrations as Array<string | { name: string; icon?: string; color?: string; displayName?: string }> | undefined;
    const handleUseTemplate = async () => {
        const workspaceId = getWorkspaceFromStorage();
        if (!workspaceId) {
            // prefer a controlled logging; replace with toast in UI as needed
            // eslint-disable-next-line no-console
            console.warn("No workspace selected");
            return;
        }

        try {
            setIsCloning(true);
            const response = (await cloneTemplate(template.id, {
                workspaceId,
                name: template.templateName,
                description: template.description,
            })) as { table_instance_id: string; workbook_id?: string };
            if (response?.workbook_id && response?.table_instance_id) {
                router.push(`/workbooks/${response.workbook_id}/${response.table_instance_id}`);
            } else if (response?.table_instance_id) {
                router.push(`/workbooks/open/${response.table_instance_id}`);
            }
        } catch (err) {
            // eslint-disable-next-line no-console
            console.error("Failed to clone template:", err);
        } finally {
            setIsCloning(false);
        }
    };

    // Compact layout for workspace templates or when forced
    if (!template.isSystemTemplate || forceCompact) {
        return (
            <Card className='overflow-hidden rounded-2xl transition-shadow hover:shadow-lg flex flex-col'>
                <CardContent className="p-0 flex flex-col">
                    <div className="flex items-start justify-between gap-2 px-5">
                        <div className="flex flex-wrap items-center gap-2">
                            {template.isSystemTemplate && (
                                <Badge
                                    variant="default"
                                    className='rounded-full border-0 bg-accent px-3 py-1 font-medium text-primary text-xs'
                                >
                                    Official
                                </Badge>
                            )}
                            {/* Show tags */}
                            {template.tags?.slice(0, 2)?.map((tag, idx) => {
                                const tagLabel = toTitleCase(tag);
                                const colors = getTagColor();
                                return (
                                    <Badge
                                        key={idx}
                                        variant="default"
                                        className='rounded-full border-0 px-3 py-1 font-medium text-xs'
                                        style={{ backgroundColor: colors.bg, color: colors.text }}
                                    >
                                        {tagLabel}
                                    </Badge>
                                );
                            })}

                            {/* Show more badges on hover and focus - keyboard accessible tooltip */}
                            {(template.tags?.length ?? 0) > 2 && (
                                <div className='relative inline-block group'>
                                    <Badge
                                        variant="secondary"
                                        className='rounded-full px-3 py-1 font-medium text-xs cursor-pointer hover:bg-border transition-colors focus:outline-none focus:ring-2 focus:ring-primary'
                                        tabIndex={0}
                                        aria-describedby={`tags-tooltip-${template.id}`}
                                    >
                                        +{(template.tags?.length ?? 0) - 2}
                                        <span className='sr-only'>more tags</span>
                                    </Badge>

                                    {/* Tooltip - appears on hover and focus with keyboard support */}
                                    <div
                                        id={`tags-tooltip-${template.id}`}
                                        role="tooltip"
                                        className='absolute left-0 top-full mt-2 hidden group-hover:block group-focus-within:block focus-within:block z-50 whitespace-nowrap'
                                    >
                                        <div className='bg-card rounded-lg border border-border shadow-lg p-3' role="region" aria-label="Additional tags">
                                            <div className='flex flex-wrap gap-1.5'>
                                                {template.tags?.slice(2)?.map((tag, idx) => {
                                                    const tagLabel = toTitleCase(tag);
                                                    const colors = getTagColor();
                                                    return (
                                                        <Badge
                                                            key={idx}
                                                            variant="default"
                                                            className='rounded-full border-0 px-2 py-0.5 font-medium text-xs'
                                                            style={{ backgroundColor: colors.bg, color: colors.text }}
                                                        >
                                                            {tagLabel}
                                                        </Badge>
                                                    );
                                                })}
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            )}
                        </div>

                        <Button
                            variant="ghost"
                            size="icon"
                            className='h-7 w-7 shrink-0 p-1 transition-transform hover:scale-110 hover:bg-transparent'
                            onClick={() => onToggleFavorite(template.id)}
                            aria-pressed={isFavorite} aria-label={isFavorite ? "Remove from favourites" : "Add to favourites"}
                        >
                            <Star
                                className={`h-5 w-5 ${isFavorite ? "fill-warning text-warning" : "text-muted-foreground"
                                    }`}
                                aria-hidden="true"
                            />
                        </Button>
                    </div>

                    <div className="px-5 py-5 flex flex-col">
                        <h3
                            className='mb-3 font-semibold text-foreground text-xl leading-[1.4] line-clamp-2 wrap-anywhere font-sans'
                        >
                            {template.templateName}
                        </h3>

                        <ExpandableText
                            maxLines={3}
                            className="text-muted-foreground text-sm leading-[1.6]"
                        >
                            {template.description}
                        </ExpandableText>

                        <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                            <div className="flex min-w-0 flex-wrap items-center gap-3 font-sans">
                                <div className='flex items-center gap-1.5 text-muted-foreground text-sm'>
                                    <Eye className="h-4 w-4 text-primary" aria-hidden="true" />
                                    <span>{formatNumber(template.usageCount)} {template.usageCount === 1 ? 'use' : 'uses'}</span>
                                </div>
                                {billing && (
                                    <div className='flex items-center gap-1.5 text-muted-foreground text-sm'>
                                        <Zap className="h-4 w-4 text-success" aria-hidden="true" />
                                        <span>{template.creditCostEstimate} credits</span>
                                    </div>
                                )}
                                {(template.metadata?.estimatedExecutionTime || template.creditCostEstimate) && (
                                    <div className='flex items-center gap-1.5 text-muted-foreground text-sm'>
                                        <Clock className="h-4 w-4 text-primary" aria-hidden="true" />
                                        <span>{template.metadata?.estimatedExecutionTime ?? "2-4 mins"}</span>
                                    </div>
                                )}
                            </div>

                            <div className="flex flex-wrap items-center gap-2">
                                <Button
                                    onClick={() => router.push(`/globalTemplates/preview/${template.id}`)}
                                    variant="outline"
                                    size="sm"
                                    className='h-8 px-3 text-sm'
                                >
                                    Preview
                                </Button>

                                <Button
                                    onClick={handleUseTemplate}
                                    disabled={isCloning}
                                    size="sm"
                                    className="font-sans"
                                >
                                    {isCloning ? (
                                        <>
                                            <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                                            Creating Table...
                                        </>
                                    ) : (
                                        "Use"
                                    )}
                                </Button>
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>
        );
    }

    // Full card for system templates - FIGMA STYLE REDESIGN
    return (
        <Card className="overflow-visible border border-border shadow-sm hover:shadow-md transition-shadow flex flex-col">
            <CardContent className="px-5 flex-1 flex flex-col">
                {/* Tags Section - Figma style with pill shape */}
                <div className="mb-4 flex flex-wrap items-center gap-2">
                    {template.isSystemTemplate && (
                        <Badge
                            variant="default"
                            className='rounded-full border-0 bg-accent px-3 py-1 font-medium text-primary text-xs'
                        >
                            Official
                        </Badge>
                    )}

                    {/* Use metadata tags if available, otherwise fallback to template tags */}
                    {(metadataTags.length > 0 ? metadataTags : template.tags)?.slice(0, 4)?.map((tag, idx) => {
                        const tagLabel = toTitleCase(tag);
                        const colors = getTagColor();
                        return (
                            <Badge
                                key={idx}
                                variant="default"
                                className='rounded-full border-0 px-3 py-1 font-medium text-xs'
                                style={{ backgroundColor: colors.bg, color: colors.text }}
                            >
                                {tagLabel}
                            </Badge>
                        );
                    })}

                    {/* Show more badges on hover and focus - keyboard accessible tooltip */}
                    {((metadataTags.length > 0 ? metadataTags : template.tags)?.length ?? 0) > 4 && (
                        <div className='relative inline-block group'>
                            <Badge
                                variant="secondary"
                                className='rounded-full px-3 py-1 font-medium text-xs cursor-pointer hover:bg-border transition-colors focus:outline-none focus:ring-2 focus:ring-primary'
                                tabIndex={0}
                                aria-describedby={`tags-tooltip-full-${template.id}`}
                            >
                                +{((metadataTags.length > 0 ? metadataTags : template.tags)?.length ?? 0) - 4}
                                <span className='sr-only'>more tags</span>
                            </Badge>

                            {/* Tooltip - appears on hover and focus with keyboard support */}
                            <div
                                id={`tags-tooltip-full-${template.id}`}
                                role="tooltip"
                                className='absolute left-0 top-full mt-2 hidden group-hover:block group-focus-within:block focus-within:block z-50 whitespace-nowrap'
                            >
                                <div className='bg-card rounded-lg border border-border shadow-lg p-3' role="region" aria-label="Additional tags">
                                    <div className='flex flex-wrap gap-1.5'>
                                        {(metadataTags.length > 0 ? metadataTags : template.tags)?.slice(4)?.map((tag, idx) => {
                                            const tagLabel = toTitleCase(tag);
                                            const colors = getTagColor();
                                            return (
                                                <Badge
                                                    key={idx}
                                                    variant="default"
                                                    className='rounded-full border-0 px-2 py-0.5 font-medium text-xs'
                                                    style={{ backgroundColor: colors.bg, color: colors.text }}
                                                >
                                                    {tagLabel}
                                                </Badge>
                                            );
                                        })}
                                    </div>
                                </div>
                            </div>
                        </div>
                    )}
                </div>

                {/* Title - Figma style */}
                <h3 className='mb-4 font-bold text-foreground text-lg leading-tight line-clamp-2 wrap-anywhere font-sans'>
                    {template.templateName}
                </h3>

                {/* Description - Figma style with expandable text */}
                <div className="mb-3">
                    <ExpandableText
                        maxLines={3}
                        className="text-foreground text-sm leading-snug"
                    >
                        {template.description}
                    </ExpandableText>
                </div>

                {/* Stats - Figma style */}
                <div className='mb-3 flex flex-wrap items-center gap-4 text-muted-foreground text-sm font-sans'>
                    <div className="flex items-center gap-1.5">
                        <Eye className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                        <span>{formatNumber(template.usageCount)} {template.usageCount === 1 ? 'use' : 'uses'}</span>
                    </div>
                    {billing && (
                        <div className="flex items-center gap-1.5">
                            <Zap className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                            <span>{template.creditCostEstimate} credits</span>
                        </div>
                    )}
                    <div className="flex items-center gap-1.5">
                        <Clock className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                        <span>{template.metadata?.estimatedExecutionTime ?? "2-4 mins"}</span>
                    </div>
                </div>

                {/* Content Section */}
                <div className='flex-1 space-y-4'>
                    {/* Integrations */}
                    {integrations && integrations.length > 0 && (
                        <div>
                            <p className='mb-2 font-medium text-foreground text-sm font-sans'>
                                Required Integrations:
                            </p>
                            <div className="flex flex-wrap items-center gap-1">
                                {integrations.map((integration, idx) => {
                                    const integrationName = typeof integration === 'string' ? integration : (integration.displayName || integration.name);
                                    const name = (integrationName || "").replace(/ \(Composio\)$/, "");
                                    const Icon = Object.hasOwn(actionIcons, name) ? actionIcons[name] : undefined;
                                    const iconUrl = (typeof integration !== "string" && integration.icon)
                                        || (Object.hasOwn(INTEGRATION_ICON_URLS, name) && INTEGRATION_ICON_URLS[name])
                                        || (!Icon && name.startsWith("TexAu ") ? INTEGRATION_ICON_URLS.TexAu : null);
                                    return (
                                        <div
                                            key={`${integrationName}-${idx}`}
                                            role="img"
                                            aria-label={integrationName}
                                            title={integrationName}
                                            className="flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-card shadow-sm"
                                        >
                                            <AssetIcon
                                                src={iconUrl}
                                                alt=""
                                                className="size-5 object-contain"
                                                fallback={Icon ? <Icon aria-hidden="true" className="size-4" /> : (
                                                    <span className="text-xs font-medium">{name.slice(0, 2).toUpperCase()}</span>
                                                )}
                                            />
                                        </div>
                                    );
                                })}
                            </div>
                        </div>
                    )}

                    {/* Workflow Steps */}
                    {workflowSteps.length > 0 && (
                        <div>
                            <p className='mb-2 font-medium text-foreground text-sm font-sans'>
                                Steps:
                            </p>
                            <ol className='space-y-1.5 text-foreground text-sm leading-relaxed font-sans'>
                                {workflowSteps.slice(0, 4).map((step, idx) => (
                                    <li key={idx} className='flex gap-2'>
                                        <span className='font-medium text-foreground min-w-5'>{idx + 1}.</span>
                                        <span className='flex-1 line-clamp-1'>{step}</span>
                                    </li>
                                ))}
                            </ol>
                        </div>
                    )}
                </div>

                {/* Footer Section */}
                <div className="mt-auto flex min-h-14 flex-wrap items-center justify-between gap-2 pt-1">
                    <div className="flex items-center gap-2.5">
                        <div className='flex h-9 w-9 items-center justify-center overflow-visible rounded-full border border-border bg-card p-1.5 shadow-sm'>
                            <TexAuLogo size="sm" iconOnly className="h-6 w-6" />
                        </div>
                        <span className='font-medium text-foreground text-sm font-sans'>
                            {template.isSystemTemplate ? "TexAu" : template.organization?.name ?? (template.createdBy ? `${template.createdBy.firstName} ${template.createdBy.lastName}` : "TexAu")}
                        </span>
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                        <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => onToggleFavorite(template.id)} aria-pressed={isFavorite} aria-label={isFavorite ? "Remove from favourites" : "Add to favourites"}>
                            <Star className={`h-4 w-4 ${isFavorite ? "fill-warning text-warning" : "text-muted-foreground"}`} aria-hidden="true" />
                        </Button>

                        <Button
                            onClick={() => router.push(`/globalTemplates/preview/${template.id}`)}
                            variant="outline"
                            size="sm"
                            className='h-8 px-3 text-sm'
                        >
                            Preview
                        </Button>

                        <Button
                            onClick={handleUseTemplate}
                            disabled={isCloning}
                            size="sm"
                        >
                            {isCloning ? (
                                <>
                                    <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                                    Creating Table...
                                </>
                            ) : (
                                "Use"
                            )}
                        </Button>
                    </div>
                </div>
            </CardContent>
        </Card>
    );
}