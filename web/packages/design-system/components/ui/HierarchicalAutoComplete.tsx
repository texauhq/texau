import React, { useState, useEffect, useRef, useMemo, useCallback } from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown, ChevronRight, Check } from 'lucide-react';
import { Input } from './input';

// Global container management with reference counting
let dropdownContainer: HTMLDivElement | null = null;
let containerRefCount = 0;

const getDropdownContainer = () => {
    if (!dropdownContainer) {
        dropdownContainer = document.createElement('div');
        dropdownContainer.id = 'hierarchical-autocomplete-dropdown-container';
        dropdownContainer.style.position = 'fixed';
        dropdownContainer.style.top = '0';
        dropdownContainer.style.left = '0';
        dropdownContainer.style.width = '0';
        dropdownContainer.style.height = '0';
        dropdownContainer.style.zIndex = '2147483647';
        dropdownContainer.style.pointerEvents = 'none';
        document.body.appendChild(dropdownContainer);
    }
    containerRefCount++;
    return dropdownContainer;
};

const releaseDropdownContainer = () => {
    containerRefCount--;
    if (containerRefCount <= 0 && dropdownContainer) {
        // Clean up container when no more components are using it
        document.body.removeChild(dropdownContainer);
        dropdownContainer = null;
        containerRefCount = 0;
    }
};

/**
 * Represents a column option with hierarchical structure support.
 */
export interface HierarchicalColumnOption {
    id: string;
    name: string;
    displayName?: string;
    columnType?: string;
    parentColumnId?: string | null;  //Links to parent column for hierarchy
    processorConfig?: any;
    disabled?: boolean;
    disabledReason?: string;
}

/**
 * Props for the HierarchicalAutoComplete component.
 */
export interface HierarchicalAutoCompleteProps {
    placeholder: string;
    value: string;
    onChange: (value: string) => void;
    options: HierarchicalColumnOption[] | any[];
    disabled?: boolean;
    className?: string;
    /** Automatically disable processor columns that don't have a prompt_id */
    autoDisableProcessorsWithoutPrompt?: boolean;
    /** Extract display name from column object - used when passing raw table columns */
    getDisplayName?: (col: any) => string;
}

// Internal tree node structure
// Internal tree node structure
interface TreeNodeData {
    id: string;
    name: string;
    displayName?: string;
    columnType?: string;
    parentColumnId?: string | null;
    processorConfig?: any;
    children: TreeNodeData[]; // Nested children
    level: number;    // Depth in tree (for indentation)
    hasChildren: boolean;
    disabled?: boolean;
    disabledReason?: string;
}

// Flat list item for efficient rendering
interface FlatTreeNode extends TreeNodeData {
    flatIndex: number;  // Pre-computed index in the flat list
}

/**
 * HierarchicalAutoComplete component with tree-structured dropdown.
 */
export const HierarchicalAutoComplete = ({
    placeholder,
    value,
    onChange,
    options,
    disabled = false,
    className = "",
    autoDisableProcessorsWithoutPrompt = false,
    getDisplayName
}: HierarchicalAutoCompleteProps) => {
    const [isOpen, setIsOpen] = useState(false);    // Dropdown visibility
    const [searchTerm, setSearchTerm] = useState('');  // Search query
    const [highlightedIndex, setHighlightedIndex] = useState(-1);
    const [expandedNodes, setExpandedNodes] = useState<Set<string>>(new Set());
    const inputRef = useRef<HTMLDivElement>(null);
    const dropdownRef = useRef<HTMLDivElement>(null);
    const [dropdownPosition, setDropdownPosition] = useState<{
        top?: number;
        bottom?: number;
        left: number;
        width: number;
        maxHeight: number;
    } | null>(null);

    // Normalize options to HierarchicalColumnOption format
    const normalizedOptions = useMemo(() => {
        return options.map(col => {
            // Check if already normalized (has id, name, etc.)
            if ('id' in col && 'name' in col && 'columnType' in col) {
                return col as HierarchicalColumnOption;
            }
            // Raw table column format - transform it
            return {
                id: col.id,
                name: col.name,
                displayName: getDisplayName ? getDisplayName(col) : (col.displayName || col.columnName || col.name),
                columnType: col.columnType,
                parentColumnId: col.parentColumnId,
                processorConfig: col.processorConfig,
                disabled: undefined,
                disabledReason: undefined,
            };
        });
    }, [options, getDisplayName]);

    // Helper function to check if a processor column has prompt_id
    const isProcessorWithoutPromptId = useCallback((col: HierarchicalColumnOption): boolean => {
        if (col.columnType !== 'processor') {
            return false;
        }
        const hasPromptId = typeof col.processorConfig === 'object' &&
                          col.processorConfig !== null &&
                          'prompt_id' in col.processorConfig;
        return !hasPromptId;
    }, []);

    // Auto-disable processor columns without prompt_id if enabled
    const processedOptions = useMemo(() => {
        if (!autoDisableProcessorsWithoutPrompt) {
            return normalizedOptions;
        }
        return normalizedOptions.map(col => {
            const shouldDisable = isProcessorWithoutPromptId(col);
            return {
                ...col,
                disabled: shouldDisable ? true : col.disabled,
                disabledReason: shouldDisable ? 'This column cannot be used as input' : col.disabledReason
            };
        });
    }, [normalizedOptions, autoDisableProcessorsWithoutPrompt, isProcessorWithoutPromptId]);

    // Find selected option for display
    const selectedOption = useMemo(() => {
        return processedOptions.find(opt => opt.id === value);
    }, [processedOptions, value]);

    // Container cleanup on unmount - prevents memory leaks
    useEffect(() => {
        // Acquire container reference when component mounts
        getDropdownContainer();

        return () => {
            // Release container reference when component unmounts
            // Container is only removed from DOM when no components are using it
            releaseDropdownContainer();
        };
    }, []);

    // Build tree structure from flat options with pre-computed flat indices
    const { treeData, flatData } = useMemo(() => {
        // Filter out unwanted column types (only datasource and out)
        const filtered = processedOptions.filter(col => {
            const type = col.columnType;
            return type !== 'datasource' && type !== 'out';
        });

        // Build parent-child map
        const parentMap = new Map<string, TreeNodeData>();
        const childMap = new Map<string, TreeNodeData[]>();

        // First pass: create all nodes
        filtered.forEach(col => {
            parentMap.set(col.id, {
                id: col.id,
                name: col.name,
                displayName: col.displayName,
                columnType: col.columnType,
                parentColumnId: col.parentColumnId,
                processorConfig: col.processorConfig,
                children: [],
                level: 0,
                hasChildren: false,
                disabled: col.disabled,
                disabledReason: col.disabledReason
            });
        });

        // Second pass: build children arrays
        filtered.forEach(col => {
            if (col.parentColumnId && parentMap.has(col.parentColumnId)) {
                if (!childMap.has(col.parentColumnId)) {
                    childMap.set(col.parentColumnId, []);
                }
                childMap.get(col.parentColumnId)!.push(parentMap.get(col.id)!);
            }
        });

        // Mark parents as having children
        childMap.forEach((children, parentId) => {
            const node = parentMap.get(parentId);
            if (node) {
                node.children = children;
                node.hasChildren = true;
            }
        });

        // Get root nodes (no parent or parent not in map)
        const roots: TreeNodeData[] = [];
        parentMap.forEach(node => {
            if (!node.parentColumnId || !parentMap.has(node.parentColumnId)) {
                roots.push(node);
            }
        });

        // Flatten tree for keyboard nav with pre-computed indices - O(n) instead of O(n²)
        // Note: This includes ALL nodes, but we'll recalculate indices for visible nodes only
        const flatList: FlatTreeNode[] = [];
        let currentIndex = 0;

        function flattenTree(nodes: TreeNodeData[], level: number): void {
            nodes.forEach(node => {
                // All nodes are selectable (even parents)
                flatList.push({
                    ...node,
                    level,
                    flatIndex: currentIndex++
                });

                // Add children
                if (node.children && node.children.length > 0) {
                    flattenTree(node.children, level + 1);
                }
            });
        }

        flattenTree(roots, 0);

        return {
            treeData: roots,
            flatData: flatList
        };
    }, [processedOptions]);

    // Calculate visible indices based on expansion state - Single source of truth for keyboard nav
    const visibleFlatList = useMemo(() => {
        const visible: FlatTreeNode[] = [];
        let index = 0;

        function collectVisible(nodes: TreeNodeData[], level: number): void {
            nodes.forEach(node => {
                const flatNode = flatData.find(f => f.id === node.id);
                if (flatNode) {
                    visible.push({
                        ...flatNode,
                        level,
                        flatIndex: index++  // ← Recalculate index for VISIBLE nodes only
                    });
                }

                // Only add children if expanded
                if (node.children && node.children.length > 0 && expandedNodes.has(node.id)) {
                    collectVisible(node.children, level + 1);
                }
            });
        }

        collectVisible(treeData, 0);
        return visible;
    }, [treeData, flatData, expandedNodes]);

    // Filter based on search - Single source of truth for filtered results
    const { filteredTree, filteredFlat } = useMemo(() => {
        if (!searchTerm) {
            // No search: use visible flat list (respects expansion state)
            return {
                filteredTree: treeData,
                filteredFlat: visibleFlatList  // ← Uses visible indices!
            };
        }

        const searchLower = searchTerm.toLowerCase();

        // Filter tree
        function filterNode(node: TreeNodeData): TreeNodeData | null {
            const nameMatch = (node.displayName || node.name).toLowerCase().includes(searchLower);

            // Check if any descendant matches
            let hasMatchingDescendant = false;
            let filteredChildren: TreeNodeData[] = [];

            if (node.children && node.children.length > 0) {
                filteredChildren = node.children
                    .map(child => filterNode(child))
                    .filter(Boolean) as TreeNodeData[];

                if (filteredChildren.length > 0) {
                    hasMatchingDescendant = true;
                }
            }

            // Include if name matches OR has matching descendants
            if (nameMatch || hasMatchingDescendant) {
                return {
                    id: node.id,
                    name: node.name,
                    displayName: node.displayName,
                    columnType: node.columnType,
                    parentColumnId: node.parentColumnId,
                    processorConfig: node.processorConfig,
                    children: filteredChildren,
                    level: node.level,
                    hasChildren: filteredChildren.length > 0,
                    disabled: node.disabled,
                    disabledReason: node.disabledReason
                };
            }
            return null;
        }

        const filtered = treeData
            .map(node => filterNode(node))
            .filter(Boolean) as TreeNodeData[];

        // Flatten filtered tree with indices - O(n)
        // During search, ALL matching nodes are visible (auto-expanded)
        const flatList: FlatTreeNode[] = [];
        let currentIndex = 0;

        function flattenFiltered(nodes: TreeNodeData[]): void {
            nodes.forEach(node => {
                const flatNode = flatData.find(f => f.id === node.id);
                if (flatNode) {
                    flatList.push({
                        ...flatNode,
                        flatIndex: currentIndex++  // ← Recalculate for filtered results
                    });
                }

                if (node.children && node.children.length > 0) {
                    flattenFiltered(node.children);
                }
            });
        }

        flattenFiltered(filtered);

        return {
            filteredTree: filtered,
            filteredFlat: flatList
        };
    }, [treeData, flatData, searchTerm, visibleFlatList]);

    // Auto-expand nodes that have matching descendants during search
    const effectiveExpandedNodes = useMemo(() => {
        if (searchTerm) {
            const expanded = new Set<string>();
            const searchLower = searchTerm.toLowerCase();

            // Helper function to recursively check if any descendant matches
            function hasMatchingDescendant(node: TreeNodeData): boolean {
                if (!node.children || node.children.length === 0) {
                    return false;
                }

                for (const child of node.children) {
                    // Check if child matches
                    const childMatches = (child.displayName || child.name).toLowerCase().includes(searchLower);
                    if (childMatches) {
                        return true;
                    }
                    // Recursively check child's descendants
                    if (hasMatchingDescendant(child)) {
                        return true;
                    }
                }

                return false;
            }

            function collectExpanded(nodes: TreeNodeData[]) {
                nodes.forEach(node => {
                    if (node.children && node.children.length > 0) {
                        // ✅ FIXED: Check if any descendant (not just direct child) matches
                        if (hasMatchingDescendant(node)) {
                            expanded.add(node.id);
                        }
                        collectExpanded(node.children);
                    }
                });
            }
            collectExpanded(filteredTree);
            return expanded;
        }
        return expandedNodes;
    }, [expandedNodes, searchTerm, filteredTree]);

    const handleSelect = useCallback((optionId: string) => {
        onChange(optionId);
        setIsOpen(false);
        setSearchTerm('');
        setHighlightedIndex(-1);
        setTimeout(() => {
            inputRef.current?.querySelector('input')?.blur();
        }, 0);
    }, [onChange]);

    const handleToggleExpand = useCallback((nodeId: string) => {
        setExpandedNodes(prev => {
            const newSet = new Set(prev);
            if (newSet.has(nodeId)) {
                newSet.delete(nodeId);
            } else {
                newSet.add(nodeId);
            }
            return newSet;
        });
    }, []);

    const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        setSearchTerm(e.target.value);
    };

    const updateDropdownPosition = useCallback(() => {
        if (inputRef.current) {
            const rect = inputRef.current.getBoundingClientRect();
            const viewportWidth = window.innerWidth;
            const viewportHeight = window.innerHeight;
            const MARGIN = 8;
            const PREFERRED_MAX_HEIGHT = 240; // matches former max-h-60
            const MIN_HEIGHT = 120;
            // The trigger can be squeezed very narrow inside tight layouts (e.g. a
            // filter row sharing space with an operator select and value input).
            // Column names are often longer than that, so give the dropdown a
            // sensible minimum width rather than clipping text to the trigger's width.
            const MIN_DROPDOWN_WIDTH = 220;

            const spaceBelow = viewportHeight - rect.bottom - MARGIN;
            const spaceAbove = rect.top - MARGIN;

            // Flip upward when there isn't enough room below and above has more space.
            const openUpward = spaceBelow < PREFERRED_MAX_HEIGHT && spaceAbove > spaceBelow;
            const availableSpace = Math.max(0, openUpward ? spaceAbove : spaceBelow);
            const maxHeight = Math.min(PREFERRED_MAX_HEIGHT, Math.max(MIN_HEIGHT, availableSpace));

            const desiredWidth = Math.max(rect.width, MIN_DROPDOWN_WIDTH);
            const maxAvailableWidth = viewportWidth - MARGIN * 2;
            const width = Math.min(desiredWidth, maxAvailableWidth);
            // Shift the dropdown left if it would otherwise overflow the right edge,
            // but never past the left margin.
            const left = Math.max(MARGIN, Math.min(rect.left, viewportWidth - MARGIN - width));

            setDropdownPosition({
                top: openUpward ? undefined : rect.bottom + 4,
                bottom: openUpward ? viewportHeight - rect.top + 4 : undefined,
                left,
                width,
                maxHeight,
            });
        }
    }, []);

    useEffect(() => {
        if (isOpen) {
            updateDropdownPosition();
            const handleScroll = () => updateDropdownPosition();
            const handleResize = () => updateDropdownPosition();

            window.addEventListener('scroll', handleScroll, true);
            window.addEventListener('resize', handleResize);

            return () => {
                window.removeEventListener('scroll', handleScroll, true);
                window.removeEventListener('resize', handleResize);
            };
        }
    }, [isOpen, updateDropdownPosition]);

    useEffect(() => {
        if (isOpen) {
            setHighlightedIndex(-1);
        } else {
            // Clear search term when dropdown closes
            setSearchTerm('');
        }
    }, [searchTerm, isOpen]);

    // Auto-expand all nodes when dropdown opens
    useEffect(() => {
        if (isOpen) {
            // Collect all node IDs that have children
            const allParentIds = new Set<string>();
            function collectParentIds(nodes: TreeNodeData[]) {
                nodes.forEach(node => {
                    if (node.children && node.children.length > 0) {
                        allParentIds.add(node.id);
                        collectParentIds(node.children);
                    }
                });
            }
            collectParentIds(treeData);
            setExpandedNodes(allParentIds);
        }
    }, [isOpen, treeData]);

    // Close dropdown when clicking outside
    useEffect(() => {
        if (!isOpen) return;

        const handleOutsideClick = (event: MouseEvent) => {
            const target = event.target as Node;

            // Check if click is outside input and dropdown
            const isOutsideInput = inputRef.current && !inputRef.current.contains(target);
            const isOutsideDropdown = dropdownRef.current && !dropdownRef.current.contains(target);

            if (isOutsideInput && isOutsideDropdown) {
                setIsOpen(false);
                setHighlightedIndex(-1);
            }
        };

        document.addEventListener('mousedown', handleOutsideClick);

        return () => {
            document.removeEventListener('mousedown', handleOutsideClick);
        };
    }, [isOpen]);

    const handleInputFocus = () => {
        if (!disabled) {
            setIsOpen(true);
        }
    };

    const handleInputClick = () => {
        if (!disabled && !isOpen) {
            // Only open if closed, don't toggle
            setIsOpen(true);
        }
    };

    const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (disabled) return;

        if (!isOpen && (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter')) {
            setIsOpen(true);
            e.preventDefault();
            return;
        }

        if (!isOpen) return;

        switch (e.key) {
            case 'ArrowDown':
                e.preventDefault();
                setHighlightedIndex(prev => {
                    const nextIndex = prev < filteredFlat.length - 1 ? prev + 1 : 0;
                    return nextIndex;
                });
                break;
            case 'ArrowUp':
                e.preventDefault();
                setHighlightedIndex(prev => {
                    const nextIndex = prev > 0 ? prev - 1 : filteredFlat.length - 1;
                    return nextIndex;
                });
                break;
            case 'Enter':
                e.preventDefault();
                if (highlightedIndex >= 0 && highlightedIndex < filteredFlat.length) {
                    handleSelect(filteredFlat[highlightedIndex].id);
                }
                break;
            case 'Escape':
                e.preventDefault();
                setIsOpen(false);
                setHighlightedIndex(-1);
                inputRef.current?.querySelector('input')?.blur();
                break;
            case 'Tab':
                setIsOpen(false);
                setHighlightedIndex(-1);
                break;
        }
    };

    const handleChevronClick = () => {
        if (isOpen) {
            setIsOpen(false);
        } else {
            setIsOpen(true);
            if (inputRef.current) {
                inputRef.current.querySelector('input')?.focus();
            }
        }
    };

    const renderTreeNode = (node: FlatTreeNode): React.ReactNode => {
        const isExpanded = effectiveExpandedNodes.has(node.id);
        const isHighlighted = highlightedIndex === node.flatIndex;
        const isSelected = value === node.id;
        const hasChildren = node.children && node.children.length > 0;
        const indentation = node.level * 16;
        const isDisabled = node.disabled;

        // Check if this is a processor column with prompt_id (AI Column)
        const isAIProcessor = node.columnType === 'processor' &&
                            typeof node.processorConfig === 'object' &&
                            node.processorConfig !== null &&
                            'prompt_id' in node.processorConfig;

        // Display text for column type
        const columnTypeDisplay = isAIProcessor ? 'AI Column' : (node.columnType || '');

        return (
            <div key={node.id}>
                <div
                    className={`px-3 py-2 flex items-center justify-between select-none ${
                        !isDisabled && (isHighlighted ? 'bg-accent' : 'hover:bg-muted')
                    }`}
                    style={{ paddingLeft: `${indentation + 12}px` }}
                >
                    <div className="flex items-center gap-2 flex-1">
                        {hasChildren && (
                            <button
                                type="button"
                                className="flex-shrink-0 w-5 h-5 flex items-center justify-center hover:bg-border rounded cursor-pointer"
                                onClick={(e) => {
                                    e.stopPropagation();
                                    handleToggleExpand(node.id);
                                }}
                            >
                                {isExpanded ? (
                                    <ChevronDown className="w-3 h-3 text-muted-foreground" />
                                ) : (
                                    <ChevronRight className="w-3 h-3 text-muted-foreground" />
                                )}
                            </button>
                        )}
                        {!hasChildren && <div className="w-5" />}
                        <div
                            className={`flex-1 ${isDisabled ? 'cursor-not-allowed' : 'cursor-pointer'}`}
                            onClick={() => !isDisabled && handleSelect(node.id)}
                            onMouseEnter={() => !isDisabled && setHighlightedIndex(node.flatIndex)}
                            title={isDisabled ? node.disabledReason : undefined}
                        >
                            <div className={`text-sm break-words ${hasChildren ? 'font-semibold text-foreground' : 'font-medium text-foreground'}`}>
                                {node.displayName || node.name}
                            </div>
                            {columnTypeDisplay && !hasChildren && (
                                <div className="text-xs break-words text-muted-foreground">{columnTypeDisplay}</div>
                            )}
                        </div>
                    </div>
                    {isSelected && !isDisabled && (
                        <Check className="w-4 h-4 text-primary flex-shrink-0" />
                    )}
                </div>

                {hasChildren && isExpanded && node.children.map((child) => {
                    // Find child in flatData by ID
                    const childFlatNode = filteredFlat.find(f => f.id === child.id);
                    return childFlatNode ? renderTreeNode(childFlatNode) : null;
                })}
            </div>
        );
    };

    // Render only root nodes (level 0) from flat list - children are rendered recursively
    const renderTree = (): React.ReactNode => {
        const rootNodes = filteredFlat.filter(node => node.level === 0);
        return rootNodes.map(node => renderTreeNode(node));
    };

    const dropdownContent = isOpen && !disabled && dropdownPosition ? (
        <div
            ref={dropdownRef}
            className="fixed bg-card border border-border rounded-lg shadow-2xl overflow-y-auto"
            style={{
                top: dropdownPosition.top !== undefined ? `${dropdownPosition.top}px` : undefined,
                bottom: dropdownPosition.bottom !== undefined ? `${dropdownPosition.bottom}px` : undefined,
                left: `${dropdownPosition.left}px`,
                width: `${dropdownPosition.width}px`,
                maxHeight: `${dropdownPosition.maxHeight}px`,
                zIndex: 1,
                pointerEvents: 'auto',
                overscrollBehavior: 'contain',
            }}
            onWheel={(e) => {
                e.stopPropagation();
            }}
        >
            {filteredFlat.length > 0 ? (
                <div>
                    {renderTree()}
                </div>
            ) : (
                <div className="px-3 py-2">
                    <div className="text-sm text-muted-foreground">No columns found</div>
                </div>
            )}
        </div>
    ) : null;

    return (
        <>
            <div ref={inputRef} className={`relative ${className}`}>
                <Input
                    placeholder={placeholder}
                    value={isOpen ? searchTerm : (selectedOption?.displayName || selectedOption?.name || '')}
                    onChange={handleInputChange}
                    onFocus={handleInputFocus}
                    onClick={handleInputClick}
                    onKeyDown={handleKeyDown}
                    disabled={disabled}
                    inputClassName={`pr-10 ${isOpen ? '' : 'cursor-pointer'}`}
                    className="space-y-0"
                    readOnly={!isOpen}
                />
                <div className="absolute right-3 top-1/2 transform -translate-y-1/2 z-10 pointer-events-auto">
                    <ChevronDown
                        className={`w-4 h-4 text-muted-foreground cursor-pointer transition-transform ${disabled ? 'opacity-50 cursor-not-allowed' : 'hover:text-muted-foreground/80'} ${isOpen ? 'rotate-180' : ''}`}
                        onClick={handleChevronClick}
                    />
                </div>
            </div>
            {typeof document !== 'undefined' && dropdownContent && createPortal(dropdownContent, getDropdownContainer())}
        </>
    );
};