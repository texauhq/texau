import React, { useState, useEffect, useRef, useCallback } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Card, CardContent } from '@repo/design-system/components/ui/card';
import { Separator } from '@repo/design-system/components/ui/separator';
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@repo/design-system/components/ui/command';
import { Popover, PopoverContent, PopoverTrigger } from '@repo/design-system/components/ui/popover';
import {
    Search,
    Filter,
    Clock,
    TrendingUp,
    X,
    Star,
    User,
    Building,
    Tag,
    Calendar,
    ChevronDown
} from 'lucide-react';

interface SearchFilter {
    id: string;
    label: string;
    value: string;
    type: 'text' | 'date' | 'select' | 'user';
    icon?: React.ReactNode;
}

interface SearchSuggestion {
    id: string;
    text: string;
    type: 'recent' | 'trending' | 'suggestion';
    category?: string;
    count?: number;
}

const searchSuggestions: SearchSuggestion[] = [
    { id: '1', text: 'AI companies', type: 'trending', category: 'Companies', count: 156 },
    { id: '2', text: 'Q4 revenue reports', type: 'recent', category: 'Reports' },
    { id: '3', text: 'San Francisco startups', type: 'suggestion', category: 'Location', count: 89 },
    { id: '4', text: 'Series A funding', type: 'trending', category: 'Funding', count: 234 },
    { id: '5', text: 'Enterprise software', type: 'recent', category: 'Industry' },
    { id: '6', text: 'Machine learning platforms', type: 'suggestion', category: 'Technology', count: 67 },
];

const filterOptions = [
    { id: 'company', label: 'Company', icon: <Building className="w-4 h-4" /> },
    { id: 'person', label: 'Person', icon: <User className="w-4 h-4" /> },
    { id: 'tag', label: 'Tag', icon: <Tag className="w-4 h-4" /> },
    { id: 'date', label: 'Date', icon: <Calendar className="w-4 h-4" /> },
];

export function AdvancedSearch() {
    const [searchValue, setSearchValue] = useState('');
    const [isSearchOpen, setIsSearchOpen] = useState(false);
    const [isFiltersOpen, setIsFiltersOpen] = useState(false);
    const [activeFilters, setActiveFilters] = useState<SearchFilter[]>([]);
    const [recentSearches, setRecentSearches] = useState<string[]>([
        'AI startups 2024',
        'enterprise software companies',
        'fintech funding rounds'
    ]);

    const searchInputRef = useRef<HTMLInputElement>(null);
    const filtersButtonRef = useRef<HTMLButtonElement>(null);

    // Close search popover when clicking outside
    useEffect(() => {
        const handleClickOutside = (event: MouseEvent) => {
            if (
                searchInputRef.current &&
                !searchInputRef.current.contains(event.target as Node) &&
                !filtersButtonRef.current?.contains(event.target as Node)
            ) {
                setIsSearchOpen(false);
            }
        };

        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, []);

    const handleSearch = useCallback((value: string) => {
        if (value.trim()) {
            // Add to recent searches
            setRecentSearches(prev => {
                const updated = [value, ...prev.filter(item => item !== value)].slice(0, 5);
                return updated;
            });

            // Here you would typically trigger the actual search
            console.log('Searching for:', value, 'with filters:', activeFilters);
            setIsSearchOpen(false);
        }
    }, [activeFilters]);

    const addFilter = useCallback((type: string, label: string, value: string) => {
        const newFilter: SearchFilter = {
            id: Math.random().toString(36).substring(7),
            label,
            value,
            type: type as any,
            icon: filterOptions.find(f => f.id === type)?.icon
        };
        setActiveFilters(prev => [...prev, newFilter]);
        setIsFiltersOpen(false);
    }, []);

    const removeFilter = useCallback((id: string) => {
        setActiveFilters(prev => prev.filter(f => f.id !== id));
    }, []);

    const clearAllFilters = useCallback(() => {
        setActiveFilters([]);
    }, []);

    const handleInputFocus = useCallback(() => {
        setIsSearchOpen(true);
    }, []);

    const handleInputChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setSearchValue(e.target.value);
        if (e.target.value.trim()) {
            setIsSearchOpen(true);
        }
    }, []);

    const handleInputKeyDown = useCallback((e: React.KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Enter') {
            handleSearch(searchValue);
        } else if (e.key === 'Escape') {
            setIsSearchOpen(false);
        }
    }, [searchValue, handleSearch]);

    const handleSuggestionSelect = useCallback((suggestion: SearchSuggestion) => {
        setSearchValue(suggestion.text);
        handleSearch(suggestion.text);
    }, [handleSearch]);

    const handleRecentSearchSelect = useCallback((search: string) => {
        setSearchValue(search);
        handleSearch(search);
    }, [handleSearch]);

    return (
        <div className="space-y-4">
            {/* Main Search Input */}
            <div className="relative">
                <div className="flex gap-2">

                    <Input
                        ref={searchInputRef}
                        placeholder="Search companies, people, or content..."
                        value={searchValue}
                        onChange={handleInputChange}
                        onFocus={handleInputFocus}
                        onKeyDown={handleInputKeyDown}
                        className=" text-base flex-1"
                        icon="Search"
                    />

                    {/* Filters Button - Separate from search popover */}
                    <div className="">
                        <Popover open={isFiltersOpen} onOpenChange={setIsFiltersOpen}>
                            <PopoverTrigger asChild>
                                <Button
                                    ref={filtersButtonRef}
                                    variant="outline"
                                    size="sm"
                                    onClick={(e) => {
                                        e.stopPropagation();
                                        setIsFiltersOpen(!isFiltersOpen);
                                    }}
                                >
                                    <Filter className="w-4 h-4 mr-1" />
                                    Filters
                                    {activeFilters.length > 0 && (
                                        <Badge variant="secondary" className="ml-1 h-5 px-1">
                                            {activeFilters.length}
                                        </Badge>
                                    )}
                                </Button>
                            </PopoverTrigger>
                            <PopoverContent className="w-80" align="end" side="bottom">
                                <div className="space-y-4">
                                    <div className="flex items-center justify-between">
                                        <h4 className="font-medium">Search Filters</h4>
                                        {activeFilters.length > 0 && (
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={clearAllFilters}
                                            >
                                                Clear All
                                            </Button>
                                        )}
                                    </div>

                                    <div className="grid grid-cols-2 gap-2">
                                        {filterOptions.map((option) => (
                                            <Button
                                                key={option.id}
                                                variant="outline"
                                                size="sm"
                                                onClick={() => addFilter(option.id, option.label, '')}
                                                className="justify-start"
                                            >
                                                {option.icon}
                                                <span className="ml-2">{option.label}</span>
                                            </Button>
                                        ))}
                                    </div>
                                </div>
                            </PopoverContent>
                        </Popover>
                    </div>
                </div>

                {/* Search Suggestions Popover */}
                {isSearchOpen && (
                    <div className="absolute top-full left-0 right-0 z-50 mt-1">
                        <Card className="w-full shadow-lg border-muted">
                            <Command className="w-full">
                                <CommandInput
                                    placeholder="Type to search..."
                                    value={searchValue}
                                    onValueChange={setSearchValue}
                                    className="border-0 focus:ring-0"
                                />
                                <CommandList className="max-h-96">
                                    {/* Recent Searches */}
                                    {recentSearches.length > 0 && (
                                        <CommandGroup>
                                            <div className="flex items-center gap-2 px-2 py-1.5 text-sm font-medium text-muted-foreground">
                                                <Clock className="w-4 h-4" />
                                                Recent Searches
                                            </div>
                                            {recentSearches.map((search, index) => (
                                                <CommandItem
                                                    key={index}
                                                    onSelect={() => handleRecentSearchSelect(search)}
                                                    className="cursor-pointer"
                                                >
                                                    <Clock className="w-4 h-4 mr-2 text-muted-foreground" />
                                                    {search}
                                                </CommandItem>
                                            ))}
                                        </CommandGroup>
                                    )}

                                    {recentSearches.length > 0 && <Separator />}

                                    {/* Trending & Suggestions */}
                                    <CommandGroup>
                                        <div className="flex items-center gap-2 px-2 py-1.5 text-sm font-medium text-muted-foreground">
                                            <TrendingUp className="w-4 h-4" />
                                            Trending & Suggestions
                                        </div>
                                        {searchSuggestions.map((suggestion) => (
                                            <CommandItem
                                                key={suggestion.id}
                                                onSelect={() => handleSuggestionSelect(suggestion)}
                                                className="cursor-pointer"
                                            >
                                                <div className="flex items-center justify-between w-full">
                                                    <div className="flex items-center gap-2">
                                                        {suggestion.type === 'trending' && (
                                                            <TrendingUp className="w-4 h-4 text-warning" />
                                                        )}
                                                        {suggestion.type === 'recent' && (
                                                            <Clock className="w-4 h-4 text-muted-foreground" />
                                                        )}
                                                        {suggestion.type === 'suggestion' && (
                                                            <Star className="w-4 h-4 text-primary" />
                                                        )}
                                                        <div>
                                                            <div className="font-medium">{suggestion.text}</div>
                                                            {suggestion.category && (
                                                                <div className="text-xs text-muted-foreground">
                                                                    in {suggestion.category}
                                                                </div>
                                                            )}
                                                        </div>
                                                    </div>
                                                    {suggestion.count && (
                                                        <Badge variant="secondary" className="text-xs">
                                                            {suggestion.count}
                                                        </Badge>
                                                    )}
                                                </div>
                                            </CommandItem>
                                        ))}
                                    </CommandGroup>

                                    {searchValue && (
                                        <>
                                            <Separator />
                                            <CommandGroup>
                                                <CommandItem
                                                    onSelect={() => handleSearch(searchValue)}
                                                    className="cursor-pointer"
                                                >
                                                    <Search className="w-4 h-4 mr-2 text-muted-foreground" />
                                                    Search for "{searchValue}"
                                                </CommandItem>
                                            </CommandGroup>
                                        </>
                                    )}
                                </CommandList>
                            </Command>
                        </Card>
                    </div>
                )}
            </div>

            {/* Active Filters */}
            {activeFilters.length > 0 && (
                <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm text-muted-foreground">Filters:</span>
                    {activeFilters.map((filter) => (
                        <Badge
                            key={filter.id}
                            variant="secondary"
                            className="gap-1 pr-1"
                        >
                            {filter.icon}
                            {filter.label}: {filter.value || 'Any'}
                            <Button
                                variant="ghost"
                                size="icon"
                                className="h-4 w-4"
                                onClick={() => removeFilter(filter.id)}
                            >
                                <X className="h-3 w-3" />
                            </Button>
                        </Badge>
                    ))}
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={clearAllFilters}
                    >
                        Clear all
                    </Button>
                </div>
            )}

            {/* Search Results Preview */}
            {searchValue && (
                <Card className="border-muted">
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between mb-3">
                            <h4 className="font-medium">Quick Results</h4>
                            <Button variant="ghost" size="sm">
                                View All Results
                                <ChevronDown className="w-4 h-4 ml-1" />
                            </Button>
                        </div>
                        <div className="space-y-2 text-sm">
                            <div className="flex items-center justify-between py-2 hover:bg-muted/50 rounded px-2 -mx-2">
                                <div className="flex items-center gap-2">
                                    <Building className="w-4 h-4 text-muted-foreground" />
                                    <span>OpenAI - AI Research Company</span>
                                </div>
                                <Badge variant="outline">Company</Badge>
                            </div>
                            <div className="flex items-center justify-between py-2 hover:bg-muted/50 rounded px-2 -mx-2">
                                <div className="flex items-center gap-2">
                                    <User className="w-4 h-4 text-muted-foreground" />
                                    <span>Sam Altman - CEO at OpenAI</span>
                                </div>
                                <Badge variant="outline">Person</Badge>
                            </div>
                            <div className="flex items-center justify-between py-2 hover:bg-muted/50 rounded px-2 -mx-2">
                                <div className="flex items-center gap-2">
                                    <Tag className="w-4 h-4 text-muted-foreground" />
                                    <span>#artificial-intelligence</span>
                                </div>
                                <Badge variant="outline">Tag</Badge>
                            </div>
                        </div>
                    </CardContent>
                </Card>
            )}
        </div>
    );
}