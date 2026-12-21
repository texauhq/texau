'use client';

import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { useV3 } from '@/providers/V3Provider';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import type { Prompt, PromptDetail } from '@/services/types';
import type React from 'react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@repo/design-system/components/ui/alert-dialog';
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from '@repo/design-system/components/ui/sheet';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Switch } from '@repo/design-system/components/ui/switch';
import {
  Tabs,
  TabsList,
  TabsTrigger,
} from '@repo/design-system/components/ui/tabs';
import {
  ToggleGroup,
  ToggleGroupItem,
} from '@repo/design-system/components/ui/toggle-group';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@repo/design-system/components/ui/tooltip';
import { handleError, toast } from '@repo/design-system/lib/utils';
import {
  Pencil,
  Trash2,
  Sparkles,
  Loader2,
  Info,
  Play,
  Star,
  RotateCw,
  X,
  Coins,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useWorkspace } from '@/hooks/useWorkspace';
import { Slider } from '@repo/design-system/components/ui/slider';
import {
  SettingsTableContainer,
  SettingsTableEmptyState,
  SettingsTablePagination,
  SettingsTableRowNumberCell,
} from '../components/SettingsTable';

// Pagination constants
const DEFAULT_PAGE_SIZE = 20;
const PAGE_SIZE_OPTIONS = [10, 20, 50] as const;

// Pagination state interface
interface PaginationState {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

/** Prompts table context for action cell renderers */
export type PromptsGridContext = {
  onToggleFavorite: (promptId: string) => void;
  onEdit: (prompt: Prompt) => void;
  onDelete: (prompt: Prompt) => void;
};

/** Name cell renderer */
type PromptTab = 'workspace' | 'system' | 'favourites';

function NameCell({ prompt }: { prompt: Prompt }) {
  return (
    <span className="font-medium text-foreground leading-[120%]">{prompt.name}</span>
  );
}

/** Description cell renderer */
function DescriptionCell({ prompt }: { prompt: Prompt }) {
  return (
    <div className="line-clamp-2 font-light text-foreground leading-[120%]">
      {prompt.description || 'No description'}
    </div>
  );
}

/** Model cell renderer */
function ModelCell({ prompt }: { prompt: Prompt }) {
  return (
    <span className="font-light text-foreground leading-[120%]">
      {prompt.model?.name || 'N/A'}
    </span>
  );
}

/** Tags cell renderer - neutral pills that wrap, matching Integrations' Category style */
function TagsCell({ prompt }: { prompt: Prompt }) {
  const tags = prompt.tags ?? [];
  if (tags.length === 0) {
    return <span className="text-muted-foreground">—</span>;
  }

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {tags.map((tag) => (
        <Badge key={tag} variant="outline" className="rounded-full">
          {tag}
        </Badge>
      ))}
    </div>
  );
}

/** Credit cost cell renderer */
function CreditCostCell({ prompt }: { prompt: Prompt }) {
  if (prompt.creditCostEstimate === undefined || prompt.creditCostEstimate === null) {
    return (
      <div className="font-light text-foreground leading-[120%]">N/A</div>
    );
  }

  return (
    <div className="flex items-center gap-1 font-light text-foreground leading-[120%]">
      <Coins className="h-3.5 w-3.5 shrink-0 text-success" />
      {prompt.creditCostEstimate}
    </div>
  );
}

/** Icon action button with a styled tooltip, shared by every row action */
function ActionButton({
  label,
  onClick,
  children,
  pressed,
}: {
  label: string;
  onClick: (e: React.MouseEvent) => void;
  children: React.ReactNode;
  pressed?: boolean;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="h-8 w-8"
          onClick={onClick}
          aria-label={label}
          aria-pressed={pressed}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="bottom">{label}</TooltipContent>
    </Tooltip>
  );
}

/** Actions cell renderer */
function ActionsCell({
  prompt,
  context,
}: { prompt: Prompt; context: PromptsGridContext }) {
  const isSystemPrompt = prompt.source === 'system';
  const isFavorite = prompt.isFavorite;

  return (
    <div className="flex flex-wrap items-center justify-end gap-1 xl:flex-nowrap xl:gap-2">
      <ActionButton
        label={isFavorite ? 'Remove from favourites' : 'Add to favourites'}
        pressed={isFavorite}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          context.onToggleFavorite(prompt.id);
        }}
      >
        <Star
          className={`h-4 w-4 ${isFavorite ? 'fill-warning text-warning' : 'text-muted-foreground'}`}
        />
      </ActionButton>
      {!isSystemPrompt && (
        <ActionButton
          label="Edit prompt"
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            context.onEdit(prompt);
          }}
        >
          <Pencil className="h-4 w-4 text-muted-foreground" />
        </ActionButton>
      )}
      {!isSystemPrompt && (
        <ActionButton
          label="Delete prompt"
          onClick={(e) => {
            e.preventDefault();
            e.stopPropagation();
            context.onDelete(prompt);
          }}
        >
          <Trash2 className="h-4 w-4 text-destructive" />
        </ActionButton>
      )}
    </div>
  );
}

function promptForm(promptData: PromptDetail) {
  return {
    name: promptData.name || '',
    description: promptData.description || '',
    systemPrompt: promptData.systemPrompt || '',
    userPrompt: promptData.userPrompt || '',
    modelId: promptData.modelId || '',
    useWebSearch: promptData.use_web_search || false,
    temperature: promptData.temperature || '0.7',
    outputType: promptData.outputType || 'json',
    outputColumnFormat: promptData.outputColumnFormat || '',
  };
}

/**
 * PromptsPage Component - Displays prompts with tabs and table layout
 */
const PromptsPage = () => {
  const {
    getPrompts,
    updatePrompt,
    deletePrompt,
    getPromptById,
    toggleFavorite,
    getAiModels,
    isAuthReady,
    testPrompt,
    generatePromptFromDescription,
  } = useWorkspaceTablesApi();
  const { currentWorkspace } = useWorkspace();

  const v3 = useV3();
  const [prompts, setPrompts] = useState<Prompt[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pagination, setPagination] = useState<PaginationState>({
    page: 1,
    limit: DEFAULT_PAGE_SIZE,
    total: 0,
    totalPages: 0,
  });
  const [activeTab, setActiveTab] = useState<
    'workspace' | 'system' | 'favourites'
  >('workspace');

  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [promptToDelete, setPromptToDelete] = useState<Prompt | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);

  const [editModalOpen, setEditModalOpen] = useState(false);
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const promptOpener = useRef<HTMLElement | null>(null);
  const draftDismissedBy = useRef<HTMLElement | null>(null);
  const editRequest = useRef(0);
  const [selectedPrompt, setSelectedPrompt] = useState<PromptDetail | null>(
    null
  );
  const [isLoadingPromptDetail, setIsLoadingPromptDetail] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [aiModels, setAiModels] = useState<any[]>([]);

  // Input values for {{uuid}} variables
  const [testInputs, setTestInputs] = useState<Record<string, string>>({});
  const [testResult, setTestResult] = useState<any>(null);
  const [isTesting, setIsTesting] = useState(false);
  const [isRegenerating, setIsRegenerating] = useState(false);
  const [showTestResult, setShowTestResult] = useState(false);

  // AI Generation state
  const [isGenerating, setIsGenerating] = useState(false);
  const [hasGeneratedDescription, setHasGeneratedDescription] = useState(false);

  // Editable form state
  const [editFormData, setEditFormData] = useState({
    name: '',
    description: '',
    systemPrompt: '',
    userPrompt: '',
    modelId: '',
    useWebSearch: false,
    temperature: '0.7',
    outputType: 'json',
    outputColumnFormat: '',
  });

  const isLoadingRef = useRef(false);

  // Fetch AI models when modal opens
  useEffect(() => {
    const fetchModels = async () => {
      if (!isAuthReady || !editModalOpen) return;
      try {
        const response = await getAiModels();
        setAiModels(response.data || []);
      } catch (error) {
        console.error('Failed to fetch AI models:', error);
      }
    };
    fetchModels();
  }, [isAuthReady, editModalOpen, getAiModels]);

  const loadPrompts = useCallback(
    async (
      page: number = pagination.page,
      limit: number = pagination.limit
    ) => {
      if (!isAuthReady || !currentWorkspace?.id || isLoadingRef.current) {
        return;
      }

      try {
        isLoadingRef.current = true;
        setLoading(true);
        setError(null);

        // Determine API parameters based on active tab
        let source: 'user' | 'system' | undefined;
        let isFavorite: boolean | undefined;

        switch (activeTab) {
          case 'workspace':
            source = 'user';
            break;
          case 'system':
            source = 'system';
            break;
          case 'favourites':
            isFavorite = true;
            break;
        }

        const response = await getPrompts(
          currentWorkspace.id,
          page,
          limit,
          source,
          isFavorite
        );
        setPrompts(response.data || []);

        // Update pagination from API response
        if (response.pagination) {
          setPagination({
            page: response.pagination.page,
            limit: response.pagination.limit,
            total: response.pagination.total,
            totalPages: response.pagination.totalPages,
          });
        }
      } catch (err: unknown) {
        const errorMessage =
          err instanceof Error ? err.message : 'Failed to load prompts';
        setError(errorMessage);
        setPrompts([]);
      } finally {
        setLoading(false);
        isLoadingRef.current = false;
      }
    },
    [
      isAuthReady,
      currentWorkspace?.id,
      getPrompts,
      pagination.page,
      pagination.limit,
      activeTab,
    ]
  );

  useEffect(() => {
    loadPrompts();
  }, [
    isAuthReady,
    currentWorkspace?.id,
    loadPrompts,
    pagination.page,
    pagination.limit,
  ]);

  // Reset pagination when activeTab changes
  useEffect(() => {
    setPagination((prev) => ({ ...prev, page: 1 }));
  }, [activeTab]);

  // Handle page change
  const handlePageChange = useCallback(
    (newPage: number) => {
      if (newPage >= 1 && newPage <= pagination.totalPages) {
        setPagination((prev) => ({ ...prev, page: newPage }));
      }
    },
    [pagination.totalPages]
  );

  // Handle page size change
  const handlePageSizeChange = useCallback((newSize: string) => {
    const size = Number.parseInt(newSize, 10);
    setPagination((prev) => ({ ...prev, page: 1, limit: size }));
  }, []);

  const handleDelete = useCallback((prompt: Prompt) => {
    setPromptToDelete(prompt);
    setDeleteDialogOpen(true);
  }, []);

  const confirmDelete = useCallback(async () => {
    if (!promptToDelete || !currentWorkspace?.id) {
      return;
    }

    try {
      setIsDeleting(true);
      await deletePrompt(currentWorkspace.id, promptToDelete.id);
      setPrompts((prev) => prev.filter((p) => p.id !== promptToDelete.id));
      // Update pagination total locally
      const newTotal = Math.max(0, pagination.total - 1);
      const newTotalPages = Math.max(1, Math.ceil(newTotal / pagination.limit));
      setPagination((prev) => ({
        ...prev,
        total: newTotal,
        totalPages: newTotalPages,
        page: Math.min(prev.page, newTotalPages),
      }));
      setDeleteDialogOpen(false);
      setPromptToDelete(null);
      toast.success('Prompt deleted successfully');
    } catch (err: unknown) {
      handleError(err);
    } finally {
      setIsDeleting(false);
    }
  }, [
    promptToDelete,
    currentWorkspace?.id,
    deletePrompt,
    pagination.total,
    pagination.limit,
  ]);

  const cancelDelete = useCallback(() => {
    setDeleteDialogOpen(false);
    setPromptToDelete(null);
  }, []);

  const handleEdit = useCallback(
    async (prompt: Prompt) => {
      if (!currentWorkspace?.id) return;

      const request = ++editRequest.current;
      setIsLoadingPromptDetail(true);
      setSelectedPrompt(null);
      setConfirmDiscard(false);
      setEditModalOpen(true);
      setTestInputs({}); // Reset input values
      setTestResult(null); // Reset test result
      setHasGeneratedDescription(false); // Reset generation state

      try {
        const response = await getPromptById(currentWorkspace.id, prompt.id);
        if (request !== editRequest.current) return;
        const promptData = response.data;
        setSelectedPrompt(promptData);

        // Populate form data
        setEditFormData(promptForm(promptData));
      } catch (err: unknown) {
        if (request !== editRequest.current) return;
        handleError(err);
        toast.error('Failed to load prompt details');
        setEditModalOpen(false);
      } finally {
        if (request === editRequest.current) setIsLoadingPromptDetail(false);
      }
    },
    [currentWorkspace?.id, getPromptById]
  );

  const hasFormChanges = selectedPrompt != null && JSON.stringify(editFormData) !== JSON.stringify(promptForm(selectedPrompt));
  const promptBusy = isSaving || isTesting || isGenerating || isRegenerating;

  function closePrompt() {
    editRequest.current++;
    draftDismissedBy.current = null;
    setConfirmDiscard(false);
    setEditModalOpen(false);
    setTestInputs({});
    setTestResult(null);
  }

  function requestPromptClose() {
    if (promptBusy) return;
    if (!hasFormChanges) {
      closePrompt();
      return;
    }
    const focused = document.activeElement;
    draftDismissedBy.current = focused instanceof HTMLElement && focused.closest('[data-slot=sheet-content]')
      ? focused
      : null;
    setConfirmDiscard(true);
  }

  const handleToggleFavorite = useCallback(
    async (promptId: string) => {
      try {
        const response = await toggleFavorite(promptId);
        // Update local state based on API response
        setPrompts((prevPrompts) =>
          prevPrompts.map((prompt) =>
            prompt.id === promptId
              ? { ...prompt, isFavorite: response.isFavorite }
              : prompt
          )
        );
      } catch (error: unknown) {
        handleError(error);
      }
    },
    [toggleFavorite]
  );

  const handleGeneratePrompt = useCallback(async () => {
    if (!editFormData.description?.trim() || !currentWorkspace?.id) {
      toast.error('Please enter a description');
      return;
    }

    setIsGenerating(true);
    try {
      // For now, use empty columns array as we're in the settings page
      // In the table context, you would pass actual columns
      const response = await generatePromptFromDescription(
        currentWorkspace.id,
        {
          description: editFormData.description,
          availableColumns: [],
          outputFormat: editFormData.outputType as 'json' | 'text',
          modelId: editFormData.modelId || undefined,
        }
      );

      const generated = response.data;

      // Update form with generated prompts
      setEditFormData((prev) => ({
        ...prev,
        systemPrompt: generated.systemPrompt,
        userPrompt: generated.userPrompt,
        outputType: generated.outputType,
      }));

      setHasGeneratedDescription(true);
      toast.success('Prompts generated successfully!');
    } catch (error: unknown) {
      handleError(error);
      toast.error('Failed to generate prompts');
    } finally {
      setIsGenerating(false);
    }
  }, [
    editFormData.description,
    currentWorkspace?.id,
    editFormData.outputType,
    editFormData.modelId,
    generatePromptFromDescription,
  ]);

  // Extract variable placeholders from userPrompt
  // Supports both named variables (e.g., {{email_address}} or {{email_address?}}) and UUIDs
  const extractVariables = useCallback((prompt: string): string[] => {
    if (!prompt) return [];
    // Match {{variable_name}} or {{variable_name?}} where variable_name can be alphanumeric with underscores
    // Non-greedy match to capture name before optional ?
    const regex = /\{\{([a-zA-Z0-9_]+?)\}\}/g;
    const matches: string[] = [];
    let match;
    while ((match = regex.exec(prompt)) !== null) {
      const varName = match[1].replace(/\?$/, ''); // Remove trailing ? if present
      if (!matches.includes(varName)) {
        matches.push(varName);
      }
    }
    return matches;
  }, []);

  // Convert variable name to friendly label
  const getVariableLabel = useCallback((variableName: string): string => {
    // Convert snake_case or camelCase to Title Case
    return variableName
      .replace(/_/g, ' ')
      .replace(/([A-Z])/g, ' $1')
      .trim()
      .split(' ')
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
      .join(' ');
  }, []);

  // Get variables from edit form (not selectedPrompt) so tests reflect unsaved edits
  const promptVariables = useMemo(() => {
    if (!editFormData.userPrompt) return [];
    return extractVariables(editFormData.userPrompt);
  }, [editFormData.userPrompt, extractVariables]);

  // Calculate character limits based on selected model (divide maxInputCharacter by 2)
  const selectedModel = useMemo(() => {
    return aiModels.find((m) => m.id === editFormData.modelId);
  }, [aiModels, editFormData.modelId]);

  const maxSystemPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 400000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  const maxUserPromptLimit = useMemo(() => {
    if (!selectedModel?.maxInputCharacter) return 400000;
    return Math.floor(selectedModel.maxInputCharacter / 2);
  }, [selectedModel]);

  // Handle testing the prompt
  const handleTestPrompt = useCallback(async () => {
    if (!selectedPrompt || !currentWorkspace?.id) return;

    // Check if all inputs are filled
    const emptyInputs = promptVariables.filter((v) => !testInputs[v]);
    if (emptyInputs.length > 0) {
      toast.error('Please fill in all input fields before testing');
      return;
    }

    setIsTesting(true);
    try {
      // Build from editFormData to test unsaved changes
      // Preserve existing max limits from selectedPrompt, or derive from selectedModel
      const maxInputCharacter =
        selectedPrompt.maxInputCharacter && selectedPrompt.maxInputCharacter > 0
          ? selectedPrompt.maxInputCharacter
          : selectedModel?.maxInputCharacter || 100000;
      const maxOutputTokens =
        selectedPrompt.maxOutputTokens && selectedPrompt.maxOutputTokens > 0
          ? selectedPrompt.maxOutputTokens
          : selectedModel?.maxOutputTokens || 4096;

      const promptData = {
        id: selectedPrompt.id,
        systemPrompt: editFormData.systemPrompt,
        userPrompt: editFormData.userPrompt,
        modelId: editFormData.modelId,
        maxInputCharacter,
        maxOutputTokens,
        temperature: editFormData.temperature || '0.7',
      };

      const response = await testPrompt(
        currentWorkspace.id,
        promptData,
        testInputs
      );

      // Extract content from response - handles new response format { data: { results: [{ rowId, content }] } }
      const result = response?.data?.results?.[0];
      if (!result || !result.content) {
        throw new Error('Invalid response format: missing content');
      }

      const content = result.content;

      // Store test results
      setTestResult({
        content,
        rawResponse: response,
      });

      setShowTestResult(true);
      toast.success('Prompt test successful!');
    } catch (error: any) {
      console.error('Failed to test prompt:', error);
      handleError(error);
      toast.error(error?.message || 'Failed to test prompt. Please try again.');
    } finally {
      setIsTesting(false);
    }
  }, [
    selectedPrompt,
    currentWorkspace?.id,
    testInputs,
    promptVariables,
    testPrompt,
    selectedModel,
    editFormData,
  ]);

  // Handle regenerating the test
  const handleRegenerateTest = useCallback(async () => {
    if (!selectedPrompt || !currentWorkspace?.id) return;

    setIsRegenerating(true);
    try {
      // Build from editFormData to test unsaved changes
      // Preserve existing max limits from selectedPrompt, or derive from selectedModel
      const maxInputCharacter =
        selectedPrompt.maxInputCharacter && selectedPrompt.maxInputCharacter > 0
          ? selectedPrompt.maxInputCharacter
          : selectedModel?.maxInputCharacter || 100000;
      const maxOutputTokens =
        selectedPrompt.maxOutputTokens && selectedPrompt.maxOutputTokens > 0
          ? selectedPrompt.maxOutputTokens
          : selectedModel?.maxOutputTokens || 4096;

      const promptData = {
        id: selectedPrompt.id,
        systemPrompt: editFormData.systemPrompt,
        userPrompt: editFormData.userPrompt,
        modelId: editFormData.modelId,
        maxInputCharacter,
        maxOutputTokens,
        temperature: editFormData.temperature || '0.7',
      };

      const response = await testPrompt(
        currentWorkspace.id,
        promptData,
        testInputs
      );

      // Extract content from response - handles new response format { data: { results: [{ rowId, content }] } }
      const result = response?.data?.results?.[0];
      if (!result || !result.content) {
        throw new Error('Invalid response format: missing content');
      }

      const content = result.content;

      // Update test results
      setTestResult({
        content,
        rawResponse: response,
      });

      toast.success('Prompt regenerated successfully!');
    } catch (error: any) {
      console.error('Failed to regenerate test:', error);
      handleError(error);
      toast.error(
        error?.message || 'Failed to regenerate test. Please try again.'
      );
    } finally {
      setIsRegenerating(false);
    }
  }, [
    selectedPrompt,
    currentWorkspace?.id,
    testInputs,
    testPrompt,
    selectedModel,
    editFormData,
  ]);

  // Handle save prompt
  const handleSavePrompt = useCallback(async () => {
    if (!currentWorkspace?.id || !selectedPrompt?.id) {
      toast.error('Unable to save prompt: missing required information');
      return;
    }

    setIsSaving(true);
    try {
      // Prepare outputColumnFormat - if it's a string, keep it as is
      // Otherwise convert object to JSON string if needed
      let outputColumnFormat =
        editFormData.outputColumnFormat ||
        selectedPrompt?.outputColumnFormat ||
        '';
      if (typeof outputColumnFormat === 'object') {
        outputColumnFormat = JSON.stringify(outputColumnFormat);
      }

      // Preserve existing max limits from selectedPrompt, or derive from the selected model
      const editedModel = aiModels.find((m) => m.id === editFormData.modelId);
      const maxInputCharacter =
        selectedPrompt?.maxInputCharacter &&
        selectedPrompt.maxInputCharacter > 0
          ? selectedPrompt.maxInputCharacter
          : editedModel?.maxInputCharacter || 100000;
      const maxOutputTokens =
        selectedPrompt?.maxOutputTokens && selectedPrompt.maxOutputTokens > 0
          ? selectedPrompt.maxOutputTokens
          : editedModel?.maxOutputTokens || 4096;

      // Call the update API with all required fields
      const response = await updatePrompt(
        currentWorkspace.id,
        selectedPrompt.id,
        {
          name: editFormData.name,
          description: editFormData.description,
          systemPrompt: editFormData.systemPrompt,
          userPrompt: editFormData.userPrompt,
          modelId: editFormData.modelId,
          temperature: editFormData.temperature,
          maxInputCharacter,
          maxOutputTokens,
          use_web_search: editFormData.useWebSearch,
          outputType:
            editFormData.outputType || selectedPrompt?.outputType || 'json',
          outputColumnFormat,
        }
      );

      // Update local state with the response
      setPrompts((prevPrompts) =>
        prevPrompts.map((prompt) =>
          prompt.id === selectedPrompt.id ? { ...prompt, ...response } : prompt
        )
      );

      // Update selected prompt with new data
      setSelectedPrompt(response);

      toast.success('Prompt saved successfully');
      setEditModalOpen(false);
    } catch (error) {
      handleError(error);
      toast.error('Failed to save prompt');
    } finally {
      setIsSaving(false);
    }
  }, [
    currentWorkspace?.id,
    selectedPrompt,
    editFormData,
    updatePrompt,
    aiModels,
  ]);

  // Create table context with callbacks
  const gridContext = useMemo<PromptsGridContext>(
    () => ({
      onToggleFavorite: handleToggleFavorite,
      onEdit: handleEdit,
      onDelete: handleDelete,
    }),
    [handleToggleFavorite, handleEdit, handleDelete]
  );

  return (
    <>
      <div className="space-y-4">
        {/* Tabs */}
        {v3 ? (
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
            value={activeTab}
            onValueChange={(value) => {
              if (value) setActiveTab(value as PromptTab);
            }}
          >
            <ToggleGroupItem value="system">System</ToggleGroupItem>
            <ToggleGroupItem value="workspace">Workspace</ToggleGroupItem>
            <ToggleGroupItem value="favourites">Favourites</ToggleGroupItem>
          </ToggleGroup>
        ) : (
          <div className="-mt-6 sticky top-0 z-10 bg-background">
            <Tabs
              value={activeTab}
              onValueChange={(value) => setActiveTab(value as PromptTab)}
            >
              <TabsList variant="underline">
                <TabsTrigger value="system">System</TabsTrigger>
                <TabsTrigger value="workspace">Workspace</TabsTrigger>
                <TabsTrigger value="favourites">Favourites</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
        )}

        {/* Content */}
        {loading ? (
          <div className="flex h-64 items-center justify-center">
            <div className="font-light text-muted-foreground text-sm">
              Loading prompts...
            </div>
          </div>
        ) : error ? (
          <div className="flex h-64 flex-col items-center justify-center gap-2">
            <div className="font-light text-destructive text-sm">
              Error: {error}
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void loadPrompts()}
            >
              Retry
            </Button>
          </div>
        ) : prompts.length === 0 ? (
          <SettingsTableEmptyState
            icon={activeTab === 'favourites' ? Star : Sparkles}
            title={
              activeTab === 'favourites'
                ? 'No favourite prompts yet'
                : 'No prompts found'
            }
            description={
              activeTab === 'workspace'
                ? 'No workspace prompts available.'
                : activeTab === 'system'
                  ? 'No system prompts available.'
                  : 'Star a prompt to add it to your favourites.'
            }
          />
        ) : (
          <>
            <SettingsTableContainer>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="hidden w-[50px] pl-6 xl:table-cell">#</TableHead>
                    <TableHead className="xl:w-[200px] xl:px-4">Name</TableHead>
                      <TableHead className="hidden w-[140px] px-4 xl:table-cell">
                      Description
                    </TableHead>
                    <TableHead className="hidden w-[150px] px-4 xl:table-cell">Model</TableHead>
                    <TableHead className="hidden w-[150px] px-4 xl:table-cell">Tags</TableHead>
                    <TableHead className="hidden w-[120px] px-4 xl:table-cell">
                      Credit Cost
                    </TableHead>
                    <TableHead className="xl:w-[150px] xl:px-4">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {prompts.map((prompt, rowIndex) => (
                    <TableRow key={prompt.id} className="min-h-14">
                      <TableCell className="hidden pl-6 xl:table-cell">
                        <SettingsTableRowNumberCell
                          value={
                            (pagination.page - 1) * pagination.limit +
                            rowIndex +
                            1
                          }
                        />
                      </TableCell>
                      <TableCell className="whitespace-normal wrap-anywhere xl:px-4">
                        <NameCell prompt={prompt} />
                        <RecordDetails className="xl:hidden">
                          <div>{prompt.description || 'No description'}</div>
                          <div>Model: {prompt.model?.name || 'N/A'}</div>
                          {prompt.tags?.length ? <div>Tags: {prompt.tags.join(', ')}</div> : null}
                          <div>Credits: {prompt.creditCostEstimate ?? 'N/A'}</div>
                        </RecordDetails>
                      </TableCell>
                      <TableCell className="hidden whitespace-normal px-4 wrap-anywhere xl:table-cell">
                        <DescriptionCell prompt={prompt} />
                      </TableCell>
                      <TableCell className="hidden whitespace-normal px-4 wrap-anywhere xl:table-cell">
                        <ModelCell prompt={prompt} />
                      </TableCell>
                      <TableCell className="hidden whitespace-normal px-4 wrap-anywhere xl:table-cell">
                        <TagsCell prompt={prompt} />
                      </TableCell>
                      <TableCell className="hidden whitespace-normal px-4 wrap-anywhere xl:table-cell">
                        <CreditCostCell prompt={prompt} />
                      </TableCell>
                      <TableCell className="w-24 align-top xl:w-auto xl:px-4 xl:align-middle">
                        <ActionsCell prompt={prompt} context={gridContext} />
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </SettingsTableContainer>

            <SettingsTablePagination
              page={pagination.page}
              limit={pagination.limit}
              totalPages={pagination.totalPages}
              onPageChange={handlePageChange}
              onPageSizeChange={handlePageSizeChange}
              pageSizeOptions={PAGE_SIZE_OPTIONS}
              totalItems={pagination.total}
              displayedItems={prompts.length}
              itemLabel="prompt"
            />
          </>
        )}
      </div>

      {/* Delete Confirmation Dialog */}
      <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Prompt</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete &quot;{promptToDelete?.name}
              &quot;? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={cancelDelete} disabled={isDeleting}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={confirmDelete}
              disabled={isDeleting}
              className="bg-destructive text-white hover:bg-destructive/90"
            >
              {isDeleting ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Edit Prompt Panel */}
      <Sheet open={editModalOpen} onOpenChange={(open) => {
        if (!open) requestPromptClose();
      }}>
        <SheetContent
          side="right"
          onOpenAutoFocus={() => {
            promptOpener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
          }}
          onCloseAutoFocus={(event) => {
            if (promptOpener.current?.isConnected) {
              event.preventDefault();
              promptOpener.current.focus();
            }
          }}
          className="flex w-full max-w-[420px] sm:max-w-[420px] flex-col gap-0 overflow-hidden p-0"
        >
          <SheetHeader className="shrink-0 bg-background px-4 pt-6 pb-4">
            <SheetTitle className="font-semibold text-foreground text-lg leading-relaxed">
              Edit Prompt
            </SheetTitle>
          </SheetHeader>

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain bg-background px-4 pt-4 pb-6">
            {isLoadingPromptDetail ? (
              <div className="flex items-center justify-center py-12">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
                <span className="ml-2 text-sm text-muted-foreground">
                  Loading prompt...
                </span>
              </div>
            ) : selectedPrompt ? (
              <div className="space-y-4 py-2">
                {/* Name */}
                <div className="space-y-1.5">
                  <div className="flex items-center gap-2">
                    <Label htmlFor="name" className="text-sm">
                      Display name *
                    </Label>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3.5 w-3.5 text-primary cursor-help" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          The name of the prompt as it will appear in your
                          workspace
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                  <Input
                    id="name"
                    value={editFormData.name}
                    onChange={(e) =>
                      setEditFormData({ ...editFormData, name: e.target.value })
                    }
                    placeholder="e.g., Generate interview questions"
                    className="h-9"
                  />
                </div>

                {/* AI Model */}
                <div className="space-y-2">
                  <div className="flex items-center gap-2">
                    <Label htmlFor="modelId">AI Model *</Label>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-4 w-4 text-primary cursor-help" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>Select the AI model to use for processing</p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                  <Select
                    value={editFormData.modelId}
                    onValueChange={(value) =>
                      setEditFormData({ ...editFormData, modelId: value })
                    }
                  >
                    <SelectTrigger id="modelId">
                      <SelectValue placeholder="Select AI model" />
                    </SelectTrigger>
                    <SelectContent>
                      {aiModels
                        .filter((m) => m.isActive)
                        .map((model) => (
                          <SelectItem key={model.id} value={model.id}>
                            {model.name}
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                </div>

                {/* Web Search Toggle */}
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <Label htmlFor="webSearch" className="text-sm">
                      Does this prompt need to search the web?
                    </Label>
                    <Switch
                      id="webSearch"
                      checked={editFormData.useWebSearch}
                      onCheckedChange={(checked) =>
                        setEditFormData({
                          ...editFormData,
                          useWebSearch: checked,
                        })
                      }
                    />
                  </div>
                  {editFormData.useWebSearch && (
                    <p className="text-muted-foreground text-xs">
                      Web search enabled. The AI will access real-time
                      information from the internet.
                    </p>
                  )}
                </div>

                {/* Description */}
                <div className="space-y-1.5">
                  <div className="flex items-center gap-2">
                    <Label htmlFor="description" className="text-sm">
                      Description *
                    </Label>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3.5 w-3.5 text-primary cursor-help" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>A brief description of what this prompt does</p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                  <Textarea
                    id="description"
                    value={editFormData.description}
                    onChange={(e) =>
                      setEditFormData({
                        ...editFormData,
                        description: e.target.value,
                      })
                    }
                    placeholder="e.g., Generates three interview questions based on an open job description"
                    className="min-h-[60px]"
                  />
                  <div className="flex items-center justify-between">
                    <div className="text-xs text-muted-foreground">
                      {editFormData.description?.length || 0} / 1000 characters
                    </div>
                    {/* Generate Button with Tooltip */}
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={handleGeneratePrompt}
                          disabled={
                            !editFormData.description?.trim() || isGenerating
                          }
                          className="h-7"
                        >
                          {isGenerating ? (
                            <>
                              <Loader2 className="mr-1.5 h-3 w-3 animate-spin" />{' '}
                              Generating...
                            </>
                          ) : (
                            <>
                              <Sparkles className="mr-1.5 h-3 w-3" />{' '}
                              {hasGeneratedDescription
                                ? 'Regenerate'
                                : 'Generate'}
                            </>
                          )}
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          Uses the current description to generate system and
                          user prompts
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                </div>

                {/* System Prompt */}
                <div className="space-y-1.5">
                  <div className="flex items-center gap-2">
                    <Label htmlFor="systemPrompt" className="text-sm">
                      System Prompt *
                    </Label>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3.5 w-3.5 text-primary cursor-help" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>
                          Instructions that define the AI's role and behavior
                        </p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                  <Textarea
                    id="systemPrompt"
                    value={editFormData.systemPrompt}
                    onChange={(e) =>
                      setEditFormData({
                        ...editFormData,
                        systemPrompt: e.target.value,
                      })
                    }
                    placeholder="e.g., You are an expert analyst."
                    className="min-h-[80px]"
                  />
                  <div className="flex items-center justify-start">
                    <div className="text-xs text-muted-foreground">
                      {editFormData.systemPrompt?.length || 0} /{' '}
                      {maxSystemPromptLimit.toLocaleString()} characters
                    </div>
                  </div>
                </div>

                {/* User Prompt */}
                <div className="space-y-1.5">
                  <div className="flex items-center gap-2">
                    <Label htmlFor="userPrompt" className="text-sm">
                      User Prompt *
                    </Label>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3.5 w-3.5 text-primary cursor-help" />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>The main instructions for the AI</p>
                      </TooltipContent>
                    </Tooltip>
                  </div>
                  <Textarea
                    id="userPrompt"
                    value={editFormData.userPrompt}
                    onChange={(e) =>
                      setEditFormData({
                        ...editFormData,
                        userPrompt: e.target.value,
                      })
                    }
                    placeholder="e.g., Analyze this data."
                    className="min-h-[80px]"
                  />
                  <div className="flex items-center justify-start">
                    <div className="text-xs text-muted-foreground">
                      {editFormData.userPrompt?.length || 0} /{' '}
                      {maxUserPromptLimit.toLocaleString()} characters
                    </div>
                  </div>
                </div>

                {/* Inputs Section - Dynamic input fields for {{variable}} placeholders */}
                {promptVariables.length > 0 && (
                  <div className="space-y-3">
                    <div className="flex items-center justify-between">
                      <Label className="text-sm font-semibold">Inputs</Label>
                      <span className="text-xs text-muted-foreground">
                        {promptVariables.length} variable
                        {promptVariables.length !== 1 ? 's' : ''} detected
                      </span>
                    </div>
                    <div className="border rounded-lg divide-y">
                      {promptVariables.map((variableName) => (
                        <div
                          key={variableName}
                          className="space-y-1 p-3 hover:bg-muted transition-colors"
                        >
                          <div className="flex items-center gap-2">
                            <span className="text-sm font-medium text-foreground">
                              {getVariableLabel(variableName)}
                            </span>
                            <span className="text-xs text-muted-foreground">
                              {'{{'}
                              {variableName}
                              {'}}'}
                            </span>
                          </div>
                          <Input
                            value={testInputs[variableName] || ''}
                            onChange={(e) =>
                              setTestInputs({
                                ...testInputs,
                                [variableName]: e.target.value,
                              })
                            }
                            placeholder={`Enter ${getVariableLabel(variableName).toLowerCase()}`}
                            className="h-9"
                          />
                        </div>
                      ))}
                    </div>
                    <p className="text-xs text-muted-foreground">
                      Provide values for each variable to test the prompt
                    </p>
                  </div>
                )}

                {/* Temperature */}
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <Label htmlFor="temperature">Temperature</Label>
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Info className="h-4 w-4 cursor-help text-primary" />
                        </TooltipTrigger>
                        <TooltipContent>
                          <p>
                            Controls randomness in AI responses. Lower values
                            are more focused, higher values are more creative.
                          </p>
                        </TooltipContent>
                      </Tooltip>
                    </div>
                    <span className="text-sm text-muted-foreground">
                      {editFormData.temperature}
                    </span>
                  </div>
                  <Slider
                    id="temperature"
                    min={0}
                    max={2}
                    step={0.1}
                    value={[parseFloat(editFormData.temperature)]}
                    onValueChange={(values) =>
                      setEditFormData({
                        ...editFormData,
                        temperature: values[0].toString(),
                      })
                    }
                    className="w-full"
                  />
                  <p className="text-xs text-muted-foreground">
                    {parseFloat(editFormData.temperature) <= 0.3
                      ? 'Precise'
                      : parseFloat(editFormData.temperature) <= 0.7
                        ? 'Balanced'
                        : parseFloat(editFormData.temperature) <= 1.0
                          ? 'Creative'
                          : 'Very Creative'}
                  </p>
                </div>

                {/* Test Button */}
                <div className="space-y-3">
                  <Button
                    variant="outline"
                    onClick={() => {
                      setShowTestResult(true);
                      handleTestPrompt();
                    }}
                    disabled={
                      isTesting ||
                      !editFormData.modelId ||
                      !editFormData.userPrompt?.trim()
                    }
                    className="w-full"
                  >
                    {isTesting ? (
                      <>
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        Testing...
                      </>
                    ) : (
                      <>
                        <Play className="mr-2 h-4 w-4" />
                        Test Prompt
                      </>
                    )}
                  </Button>

                  {/* Test Results */}
                  {showTestResult && testResult && (
                    <div className="space-y-2">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <Label className="font-medium text-foreground">
                          Test Result
                        </Label>
                        <div className="flex items-center gap-2">
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => {
                              setShowTestResult(false);
                            }}
                            disabled={isTesting || isRegenerating}
                            className="h-8"
                            aria-label="Close test results"
                          >
                            <X className="h-4 w-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => {
                              handleRegenerateTest();
                            }}
                            disabled={isTesting || isRegenerating}
                            className="h-8"
                          >
                            {isRegenerating ? (
                              <>
                                <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
                                Regenerating...
                              </>
                            ) : (
                              <>
                                <RotateCw className="mr-1.5 h-3.5 w-3.5" />
                                Regenerate
                              </>
                            )}
                          </Button>
                        </div>
                      </div>
                      <div className="max-h-96 overflow-auto overscroll-contain rounded-lg border bg-muted p-4">
                        {typeof testResult.content === 'string' ? (
                          <pre className="whitespace-pre-wrap wrap-anywhere font-mono text-foreground text-xs">
                            {testResult.content}
                          </pre>
                        ) : (
                          <pre className="whitespace-pre-wrap wrap-anywhere font-mono text-foreground text-xs">
                            {JSON.stringify(testResult.content, null, 2)}
                          </pre>
                        )}
                      </div>
                    </div>
                  )}
                </div>

                {/* Tags Display */}
                {selectedPrompt.tags && selectedPrompt.tags.length > 0 && (
                  <div className="space-y-2">
                    <Label>Tags</Label>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {selectedPrompt.tags.map((tag) => (
                        <Badge
                          key={tag}
                          variant="outline"
                          className="rounded-full"
                        >
                          {tag}
                        </Badge>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            ) : null}
          </div>

          <div className="flex shrink-0 flex-wrap justify-end gap-3 bg-background px-4 pt-4 pb-6">
            <Button
              variant="outline"
              onClick={requestPromptClose}
              disabled={promptBusy}
            >
              Cancel
            </Button>
            <Button
              onClick={handleSavePrompt}
              disabled={isSaving || isTesting || !hasFormChanges}
            >
              {isSaving ? 'Saving...' : 'Save'}
            </Button>
          </div>
          <AlertDialog open={confirmDiscard} onOpenChange={setConfirmDiscard}>
            <AlertDialogContent onCloseAutoFocus={(event) => {
              if (draftDismissedBy.current?.isConnected) {
                event.preventDefault();
                draftDismissedBy.current.focus();
              }
            }}>
              <AlertDialogHeader>
                <AlertDialogTitle>Discard prompt changes?</AlertDialogTitle>
                <AlertDialogDescription>Your changes to this prompt are unsaved.</AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>Keep editing</AlertDialogCancel>
                <AlertDialogAction onClick={closePrompt}>Discard changes</AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </SheetContent>
      </Sheet>
    </>
  );
};

export default function PromptsSettingsPage() {
  return <PromptsPage />;
}
