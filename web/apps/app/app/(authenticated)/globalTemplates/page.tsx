'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import type { Template } from '@/services/types';
import { useTemplateApi } from '@/services/useTemplateApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { toast } from '@repo/design-system/components/ui/sonner';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import dynamic from 'next/dynamic';
import { useEffect, useRef, useState } from 'react';
import { PageContainer } from '../components/v3/PageContainer';
import { TemplateGridSkeleton } from './components/TemplateGridSkeleton';

const TemplateGrid = dynamic(
  () => import('./components/TemplateGrid').then((mod) => mod.TemplateGrid),
  { loading: () => <TemplateGridSkeleton count={4} /> }
);

const tabs = [
  { value: 'global', label: 'Global', empty: 'No templates available' },
  { value: 'org', label: 'Workspace', empty: 'No workspace templates available' },
  { value: 'favorites', label: 'Favourites', empty: 'No favourite templates yet' },
];

function formatNumber(count: number) {
  return count >= 1000 ? `${(count / 1000).toFixed(1)}k` : String(count);
}

export default function GlobalTemplatesRoute() {
  const [searchQuery, setSearchQuery] = useState('');
  const [activeTab, setActiveTab] = useState('global');
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{ key: string; templates: Template[] }>();
  const [errorKey, setErrorKey] = useState('');
  const { getTemplates, toggleFavorite, isAuthReady } = useTemplateApi();
  const pendingFavorites = useRef(new Set<string>());
  const api = useRef(getTemplates);
  api.current = getTemplates;
  const { currentWorkspace } = useWorkspace();
  const workspaceId = currentWorkspace?.id;
  const key = `${activeTab}:${workspaceId ?? ''}:${attempt}`;
  const selection = useRef({ key, workspaceId });
  selection.current = { key, workspaceId };
  const withoutWorkspace = activeTab === 'org' && !workspaceId;

  useEffect(() => {
    if (!isAuthReady || withoutWorkspace) return;
    let live = true;
    const fetchPage = api.current;

    async function load() {
      const templates = new Map<string, Template>();
      let page = 1;
      let totalPages: number;
      do {
        const response = await fetchPage({
          page,
          limit: 100,
          ...(activeTab === 'org' && { workspaceId }),
          ...(activeTab === 'favorites' && { isFavorite: true }),
        });
        if (!live) return;
        for (const template of response.data) templates.set(template.id, template);
        totalPages = response.pagination?.totalPages ?? 1;
        page++;
      } while (page <= totalPages);
      setResult({ key, templates: Array.from(templates.values()) });
    }

    void load().catch(() => {
      if (live) setErrorKey(key);
    });
    return () => { live = false; };
  }, [activeTab, isAuthReady, key, withoutWorkspace, workspaceId]);

  const templates = isAuthReady && result?.key === key ? result.templates : [];
  const query = searchQuery.trim().toLowerCase();
  const matches = templates.filter((template) =>
    [template.templateName, template.description, ...(template.tags ?? [])]
      .some((value) => value?.toLowerCase().includes(query))
  );
  const favorites = new Set(templates.filter((template) => template.isFavorite).map((template) => template.id));

  async function onToggleFavorite(id: string) {
    if (pendingFavorites.current.has(id)) return;
    pendingFavorites.current.add(id);
    try {
      const { isFavorite } = await toggleFavorite(id, 'table_template');
      if (selection.current.key !== key) {
        if (selection.current.workspaceId === workspaceId) setAttempt((n) => n + 1);
        return;
      }
      setResult((previous) => previous?.key === key ? {
        key,
        templates: activeTab === 'favorites' && !isFavorite
          ? previous.templates.filter((template) => template.id !== id)
          : previous.templates.map((template) => template.id === id ? { ...template, isFavorite } : template),
      } : previous);
    } catch {
      toast.error('The favourite could not be updated. Try again.');
    } finally {
      pendingFavorites.current.delete(id);
    }
  }

  return (
    <PageContainer title="Templates">
      <Tabs value={activeTab} onValueChange={(tab) => { setActiveTab(tab); setAttempt((n) => n + 1); }} className="gap-4">
        <Input
          id="template-search"
          type="search"
          placeholder="Search templates"
          value={searchQuery}
          icon="Search"
          onChange={(event) => setSearchQuery(event.target.value)}
          aria-label="Search templates"
        />
        <TabsList variant="underline" className="flex-wrap gap-x-3 md:gap-x-8">
          {tabs.map(({ value, label }) => <TabsTrigger key={value} value={value}>{label}</TabsTrigger>)}
        </TabsList>
        {tabs.map(({ value, empty }) => (
          <TabsContent key={value} value={value} className="min-w-0">
            {activeTab !== value ? null : withoutWorkspace ? (
              <p className="py-8 text-center text-sm text-muted-foreground">Select a workspace to see its templates.</p>
            ) : errorKey === key ? (
              <div className="flex flex-wrap items-center gap-3 rounded-md border p-3 text-sm">
                <p role="alert">Templates could not load.</p>
                <Button variant="outline" size="sm" onClick={() => setAttempt((n) => n + 1)}>Retry</Button>
              </div>
            ) : !isAuthReady || result?.key !== key ? (
              <div role="status">
                <span className="sr-only">Loading templates…</span>
                <TemplateGridSkeleton count={4} />
              </div>
            ) : matches.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted-foreground">{query ? 'No templates found matching your search' : empty}</p>
            ) : (
              <TemplateGrid templates={matches} favorites={favorites} onToggleFavorite={onToggleFavorite} formatNumber={formatNumber} compact={value !== 'global'} />
            )}
          </TabsContent>
        ))}
      </Tabs>
    </PageContainer>
  );
}
