'use client';

import { useState, useMemo } from 'react';
import { ChevronRight, ChevronDown, Copy } from 'lucide-react';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { AddColumnDropdown } from './AddColumnDropdown';

interface JSONTreeViewProps {
    jsonData: any;
    onAddColumn?: (jsonPath: string, columnName: string) => void;
    onMapToExisting?: (jsonPath: string, columnName: string) => void;
    existingColumns?: Array<{ id: string; name: string; displayName?: string; columnName?: string }>;
    tableId?: string;
    showExistingMapping?: boolean;
}

interface TreeNodeProps {
    data: any;
    path: string;
    level: number;
    onAddColumn?: (jsonPath: string, columnName: string) => void;
    onMapToExisting?: (jsonPath: string, columnName: string) => void;
    existingColumns?: Array<{ id: string; name: string; displayName?: string; columnName?: string }>;
    tableId?: string;
    searchTerm?: string;
    showExistingMapping?: boolean;
}

const getValueType = (value: any): string => {
    if (value === null) return 'null';
    if (value === undefined) return 'undefined';
    if (Array.isArray(value)) return 'array';
    if (typeof value === 'object') return 'object';
    if (typeof value === 'string') {
        // Check if it's a date string
        if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}/.test(value)) {
            return 'date';
        }
        return 'string';
    }
    if (typeof value === 'number') return 'number';
    if (typeof value === 'boolean') return 'boolean';
    return 'unknown';
};

const getTypeIndicator = (type: string): string => {
    switch (type) {
        case 'string':
        case 'date':
            return 'T';
        case 'number':
            return 'N';
        case 'boolean':
            return 'B';
        case 'object':
            return 'O';
        case 'array':
            return 'A';
        case 'null':
        case 'undefined':
            return 'T';
        default:
            return 'T';
    }
};

const formatValue = (value: any, type: string): string => {
    if (value === null) return 'null';
    if (value === undefined) return 'undefined';
    if (type === 'string' && typeof value === 'string') {
        return value.length > 50 ? value.substring(0, 50) + '...' : value;
    }
    if (type === 'date' && typeof value === 'string') {
        return value;
    }
    if (typeof value === 'object') {
        // Ensure we always return a string, never an object
        return '';
    }
    // Ensure String conversion always returns a string
    const str = String(value);
    return typeof str === 'string' ? str : '';
};

const TreeNode = ({
    data,
    path,
    level,
    onAddColumn,
    onMapToExisting,
    existingColumns,
    tableId,
    searchTerm = '',
    showExistingMapping = true
}: TreeNodeProps) => {
    const [popoverOpen, setPopoverOpen] = useState(false);

    const type = getValueType(data);
    const typeIndicator = getTypeIndicator(type);
    const isExpandable = type === 'object' || type === 'array';

    // Auto-expand first 2 levels, but keep array items collapsed by default
    const [isExpanded, setIsExpanded] = useState(level < 2 && type !== 'array');

    // Filter children based on search term
    const shouldShow = useMemo(() => {
        if (!searchTerm) return true;
        const searchLower = searchTerm.toLowerCase();
        return path.toLowerCase().includes(searchLower);
    }, [path, searchTerm]);

    if (!shouldShow && !isExpandable) {
        return null;
    }

    const handleToggle = () => {
        if (isExpandable) {
            setIsExpanded(!isExpanded);
        }
    };

    const getChildCount = (): number => {
        if (type === 'array') {
            return Array.isArray(data) ? data.length : 0;
        }
        if (type === 'object') {
            return typeof data === 'object' && data !== null ? Object.keys(data).length : 0;
        }
        return 0;
    };

    const renderChildren = () => {
        if (!isExpanded || !isExpandable) return null;

        if (type === 'array' && Array.isArray(data)) {
            if (data.length === 0) {
                return (
                    <div className="pl-6 text-sm text-muted-foreground italic">Empty array</div>
                );
            }
            // For arrays, show each item as a separate expandable node
            return (
                <div className="pl-6">
                    {data.map((item, index) => {
                        const arrayPath = path ? `${path}[${index}]` : `[${index}]`;
                        return (
                            <TreeNode
                                key={arrayPath}
                                data={item}
                                path={arrayPath}
                                level={level + 1}
                                onAddColumn={onAddColumn}
                                onMapToExisting={onMapToExisting}
                                existingColumns={existingColumns}
                                tableId={tableId}
                                searchTerm={searchTerm}
                                showExistingMapping={showExistingMapping}
                            />
                        );
                    })}
                </div>
            );
        }

        if (type === 'object' && typeof data === 'object' && data !== null) {
            return (
                <div className="pl-6">
                    {Object.keys(data).map((key) => {
                        const childPath = path ? `${path}.${key}` : key;
                        return (
                            <TreeNode
                                key={childPath}
                                data={data[key]}
                                path={childPath}
                                level={level + 1}
                                onAddColumn={onAddColumn}
                                onMapToExisting={onMapToExisting}
                                existingColumns={existingColumns}
                                tableId={tableId}
                                searchTerm={searchTerm}
                                showExistingMapping={showExistingMapping}
                            />
                        );
                    })}
                </div>
            );
        }

        return null;
    };

    const displayValue = formatValue(data, type);
    const childCount = getChildCount();
    // Extract display key from path (handle both "key" and "key[0]" formats)
    const getDisplayKey = (path: string): string => {
        if (!path) return 'root';
        // Handle array notation at the end: "answers[0]" -> "answers", "form_response.answers[0]" -> "0"
        const parts = path.split('.');
        const lastPart = parts[parts.length - 1];

        // Check if last part has array notation like "[0]" or "answers[0]"
        const arrayMatch = lastPart.match(/^(.+?)\[(\d+)\]$/);
        if (arrayMatch) {
            const [, key, index] = arrayMatch;
            // If key exists (like "answers[0]"), show just the index for array items
            // If no key (like "[0]"), show the index
            return key ? `${index}` : index;
        }

        // Check if path starts with array notation like "[0]"
        const startsWithArray = path.match(/^\[(\d+)\]/);
        if (startsWithArray) {
            return startsWithArray[1];
        }

        // Regular key access
        return lastPart || 'root';
    };
    const displayKey = getDisplayKey(path);

    return (
        <div className="select-none">
            <div
                className="flex items-center gap-2 py-1 px-2 rounded hover:bg-muted group relative"
                style={{ paddingLeft: `${level * 16 + 8}px` }}
            >
                {isExpandable && (
                    <button
                        onClick={handleToggle}
                        className="flex-shrink-0 w-4 h-4 flex items-center justify-center hover:bg-border rounded"
                        style={{ color: 'var(--muted-foreground)' }}
                    >
                        {isExpanded ? (
                            <ChevronDown className="w-3 h-3" />
                        ) : (
                            <ChevronRight className="w-3 h-3" />
                        )}
                    </button>
                )}
                {!isExpandable && <div className="w-4" />}

                <span className="text-sm font-medium" style={{ color: 'var(--muted-foreground)' }}>
                    {typeIndicator}
                </span>

                <span className="text-sm font-normal" style={{ color: 'var(--foreground)' }}>
                    {displayKey}
                </span>

                {isExpandable && (
                    <span className="text-sm font-normal" style={{ color: 'var(--muted-foreground)' }}>
                        {type === 'array' ? `[${childCount}]` : `{${childCount}}`}
                    </span>
                )}

                {displayValue && (
                    <span className="text-sm font-normal flex-1 truncate" style={{ color: 'var(--muted-foreground)' }}>
                        {displayValue}
                    </span>
                )}

                {!isExpandable && (
                    <div className="absolute right-2 flex items-center gap-1">
                        <AddColumnDropdown
                            jsonPath={path}
                            keyName={displayKey}
                            onCreateColumn={onAddColumn}
                            onMapToExisting={onMapToExisting}
                            existingColumns={existingColumns || []}
                            tableId={tableId}
                            onOpenChange={setPopoverOpen}
                            showExistingMapping={showExistingMapping}
                        />
                    </div>
                )}
            </div>
            {renderChildren()}
        </div>
    );
};

export const JSONTreeView = ({
    jsonData,
    onAddColumn,
    onMapToExisting,
    existingColumns,
    tableId,
    showExistingMapping = true
}: JSONTreeViewProps) => {
    const [searchTerm, setSearchTerm] = useState('');

    if (!jsonData) {
        return (
            <div className="text-sm text-muted-foreground p-4">
                Enter valid JSON to view the tree structure
            </div>
        );
    }

    return (
        <div className="flex flex-col gap-2">
            <Input
                type="text"
                icon="Search"
                placeholder="Search"
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                className="w-full"
                style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}
            />

            <div className="rounded-lg border" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}>
                <div className="p-2">
                    <TreeNode
                        data={jsonData}
                        path=""
                        level={0}
                        onAddColumn={onAddColumn}
                        onMapToExisting={onMapToExisting}
                        existingColumns={existingColumns}
                        tableId={tableId}
                        searchTerm={searchTerm}
                        showExistingMapping={showExistingMapping}
                    />
                </div>
            </div>
        </div>
    );
};

