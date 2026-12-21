import React, { useState, useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import { ChevronDown, Check } from 'lucide-react';
import { Input } from './input';

/**
 * Represents a column option in the autocomplete dropdown.
 * 
 * @interface ColumnOption
 * @property {string} id - Unique identifier for the option
 * @property {string} name - Display name of the option
 * @property {string} type - Type/category of the column (e.g., 'text', 'number', 'date')
 */
export interface ColumnOption {
    id: string;
    name: string;
    type: string;
}

/**
 * Props for the AutoComplete component.
 * 
 * @interface SearchableDropdownProps
 * @property {string} placeholder - Placeholder text displayed in the input field
 * @property {string} value - Current selected value (option ID or custom value)
 * @property {(value: string) => void} onChange - Callback function invoked when the value changes
 * @property {ColumnOption[]} options - Array of available options to display in the dropdown
 * @property {boolean} [disabled=false] - Whether the component is disabled
 * @property {string} [className=""] - Additional CSS classes to apply to the root element
 * @property {boolean} [freeSolo=true] - Enables free solo mode, allowing custom values not in the options list
 */
export interface SearchableDropdownProps {
    placeholder: string;
    value: string;
    onChange: (value: string) => void;
    options: ColumnOption[];
    disabled?: boolean;
    className?: string;
    freeSolo?: boolean; // New prop to enable/disable free solo mode
}

/**
 * AutoComplete component with searchable dropdown functionality.
 * 
 * Features:
 * - Searchable dropdown with keyboard navigation (Arrow keys, Enter, Escape, Tab)
 * - Free solo mode support for custom values
 * - Portal-based dropdown positioning that updates on scroll/resize
 * - Mouse and keyboard interaction support
 * - Visual feedback for selected and highlighted options
 * 
 * @component
 * @param {SearchableDropdownProps} props - Component props
 * @returns {JSX.Element} The rendered AutoComplete component
 * 
 * @example
 * ```tsx
 * <AutoComplete
 *   placeholder="Select a column"
 *   value={selectedValue}
 *   onChange={(value) => setSelectedValue(value)}
 *   options={columnOptions}
 *   freeSolo={true}
 * />
 * ```
 */
export const AutoComplete = ({
    placeholder,
    value,
    onChange,
    options,
    disabled = false,
    className = "",
    freeSolo = true // Default to true for free solo mode
}: SearchableDropdownProps) => {
    const [isOpen, setIsOpen] = useState(false);
    const [searchTerm, setSearchTerm] = useState('');
    const [selectedOption, setSelectedOption] = useState<ColumnOption | null>(
        options.find(opt => opt.id === value) || null
    );
    const [highlightedIndex, setHighlightedIndex] = useState(-1);
    const inputRef = useRef<HTMLDivElement>(null);
    const dropdownRef = useRef<HTMLDivElement>(null);
    const optionRefs = useRef<(HTMLDivElement | null)[]>([]);
    const isClickingDropdownRef = useRef(false);
    const [dropdownPosition, setDropdownPosition] = useState<{ top: number; left: number; width: number } | null>(null);

    const filteredOptions = options.filter(option =>
        option.name.toLowerCase().includes(searchTerm.toLowerCase())
    );

    // Keep internal selection in sync with controlled `value`.
    // This is critical for freeSolo: when `value` becomes a custom string,
    // we must clear `selectedOption` so the input shows the custom value.
    useEffect(() => {
        const nextSelected = options.find(opt => opt.id === value) || null;
        setSelectedOption(nextSelected);
    }, [options, value]);

    // Get all available options including custom value option
    const allOptions = filteredOptions.length > 0
        ? filteredOptions
        : (freeSolo && searchTerm && !options.some(opt => opt.name.toLowerCase() === searchTerm.toLowerCase()))
            ? []
            : [];

    const hasCustomOption = freeSolo && searchTerm && !options.some(opt => opt.name.toLowerCase() === searchTerm.toLowerCase());
    const totalOptions = allOptions.length + (hasCustomOption ? 1 : 0);

    /**
     * Handles option selection from the dropdown.
     * 
     * @param {ColumnOption} option - The selected option
     * @param {boolean} [isCustomValue=false] - Whether the selected value is a custom (free solo) value
     */
    const handleSelect = (option: ColumnOption, isCustomValue = false) => {
        if (isCustomValue) {
            onChange(searchTerm);
        } else {
            setSelectedOption(option);
            onChange(option.id);
        }
        setIsOpen(false);
        setSearchTerm('');
        setHighlightedIndex(-1);
        isClickingDropdownRef.current = false;
        // Refocus input after selection
        setTimeout(() => {
            inputRef.current?.querySelector('input')?.blur();
        }, 0);
    };

    /**
     * Handles input field value changes.
     * Updates the search term and triggers onChange callback based on freeSolo mode.
     * 
     * @param {React.ChangeEvent<HTMLInputElement>} e - Input change event
     */
    const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        const inputValue = e.target.value;
        setSearchTerm(inputValue);

        // Always update the value when in free solo mode
        if (freeSolo) {
            onChange(inputValue);
        } else {
            // Only update if it matches an existing option
            const matchingOption = options.find(opt => opt.name.toLowerCase() === inputValue.toLowerCase());
            if (matchingOption) {
                onChange(matchingOption.id);
            }
        }
    };

    /**
     * Updates the dropdown position based on the input element's bounding rect.
     * Calculates absolute positioning relative to the viewport and scroll position.
     */
    const updateDropdownPosition = () => {
        if (inputRef.current) {
            const rect = inputRef.current.getBoundingClientRect();
            setDropdownPosition({
                top: rect.bottom + window.scrollY + 4,
                left: rect.left + window.scrollX,
                width: rect.width,
            });
        }
    };

    useEffect(() => {
        if (isOpen) {
            updateDropdownPosition();
            setHighlightedIndex(-1);
            const handleScroll = () => updateDropdownPosition();
            const handleResize = () => updateDropdownPosition();

            window.addEventListener('scroll', handleScroll, true);
            window.addEventListener('resize', handleResize);

            return () => {
                window.removeEventListener('scroll', handleScroll, true);
                window.removeEventListener('resize', handleResize);
            };
        } else {
            setHighlightedIndex(-1);
        }
    }, [isOpen]);

    // Reset highlighted index when search term changes
    useEffect(() => {
        if (isOpen) {
            setHighlightedIndex(-1);
        }
    }, [searchTerm, isOpen]);

    /**
     * Handles input field focus event.
     * Opens the dropdown and initializes the search term with the selected option's name.
     */
    const handleInputFocus = () => {
        if (!disabled) {
            setIsOpen(true);
            setSearchTerm(selectedOption?.name || '');
            setHighlightedIndex(-1);
        }
    };

    /**
     * Scrolls the dropdown to bring the highlighted option into view.
     * 
     * @param {number} index - Index of the option to scroll to
     */
    const scrollToHighlighted = (index: number) => {
        const optionElement = optionRefs.current[index];
        if (optionElement) {
            optionElement.scrollIntoView({
                behavior: 'smooth',
                block: 'nearest',
            });
        }
    };

    /**
     * Handles keyboard navigation and interaction.
     * Supports:
     * - ArrowDown/ArrowUp: Navigate through options
     * - Enter: Select highlighted option or first/only option
     * - Escape: Close dropdown and blur input
     * - Tab: Close dropdown
     * 
     * @param {React.KeyboardEvent<HTMLInputElement>} e - Keyboard event
     */
    const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
        if (disabled) return;

        if (!isOpen && (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter')) {
            setIsOpen(true);
            setSearchTerm(selectedOption?.name || '');
            setHighlightedIndex(-1);
            e.preventDefault();
            return;
        }

        if (!isOpen) return;

        switch (e.key) {
            case 'ArrowDown':
                e.preventDefault();
                setHighlightedIndex((prev) => {
                    const nextIndex = prev < totalOptions - 1 ? prev + 1 : 0;
                    scrollToHighlighted(nextIndex);
                    return nextIndex;
                });
                break;
            case 'ArrowUp':
                e.preventDefault();
                setHighlightedIndex((prev) => {
                    const nextIndex = prev > 0 ? prev - 1 : totalOptions - 1;
                    scrollToHighlighted(nextIndex);
                    return nextIndex;
                });
                break;
            case 'Enter':
                e.preventDefault();
                if (highlightedIndex >= 0 && highlightedIndex < allOptions.length) {
                    handleSelect(allOptions[highlightedIndex]);
                } else if (highlightedIndex === allOptions.length && hasCustomOption) {
                    // Select custom option
                    handleSelect({ id: searchTerm, name: searchTerm, type: 'text' }, true);
                } else if (allOptions.length === 1) {
                    // If only one option, select it
                    handleSelect(allOptions[0]);
                } else if (allOptions.length === 0 && hasCustomOption) {
                    // If only custom option, select it
                    handleSelect({ id: searchTerm, name: searchTerm, type: 'text' }, true);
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

    /**
     * Handles input field blur event with delayed closing.
     * Prevents dropdown from closing when clicking on dropdown items.
     * 
     * @param {React.FocusEvent} e - Focus event
     */
    const handleInputBlur = (e: React.FocusEvent) => {
        // Delay closing to allow click on dropdown items
        setTimeout(() => {
            // Don't close if we're clicking inside the dropdown
            if (isClickingDropdownRef.current) {
                return;
            }
            // Don't close if focus moved to dropdown
            const activeElement = document.activeElement;
            if (dropdownRef.current && dropdownRef.current.contains(activeElement)) {
                return;
            }
            setIsOpen(false);
            setHighlightedIndex(-1);
        }, 150);
    };

    /**
     * Handles chevron icon click to toggle dropdown.
     * 
     * @param {React.MouseEvent} e - Mouse click event
     */
    const handleChevronClick = (e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        if (isOpen) {
            setIsOpen(false);
        } else {
            setIsOpen(true);
            setSearchTerm(selectedOption?.name || '');
            if (inputRef.current) {
                inputRef.current.querySelector('input')?.focus();
            }
        }
    };

    const dropdownContent = isOpen && !disabled && dropdownPosition ? (
        <div
            ref={dropdownRef}
            className="fixed z-[9999] bg-card border border-border rounded-lg shadow-lg max-h-60 overflow-y-auto"
            style={{
                top: `${dropdownPosition.top}px`,
                left: `${dropdownPosition.left}px`,
                width: `${dropdownPosition.width}px`,
            }}
            onMouseDown={(e) => {
                // Only prevent default if clicking on the container itself, not on options
                if (e.target === e.currentTarget) {
                    e.preventDefault();
                }
                // Mark that we're clicking inside the dropdown
                isClickingDropdownRef.current = true;
            }}
        >
            {allOptions.length > 0 || hasCustomOption ? (
                <>
                    {allOptions.map((option, index) => (
                        <div
                            key={option.id}
                            ref={(el) => {
                                optionRefs.current[index] = el;
                            }}
                            className={`px-3 py-2 cursor-pointer flex items-center justify-between ${highlightedIndex === index
                                ? 'bg-accent hover:bg-accent/80'
                                : 'hover:bg-muted'
                                }`}
                            onMouseDown={(e) => {
                                e.preventDefault();
                                e.stopPropagation();
                                isClickingDropdownRef.current = true;
                            }}
                            onClick={(e) => {
                                e.preventDefault();
                                e.stopPropagation();
                                handleSelect(option);
                            }}
                            onMouseEnter={() => setHighlightedIndex(index)}
                        >
                            <div>
                                <div className="text-sm font-medium text-foreground">{option.name}</div>
                                <div className="text-xs text-muted-foreground capitalize">{option.type}</div>
                            </div>
                            {selectedOption?.id === option.id && (
                                <Check className="w-4 h-4 text-primary" />
                            )}
                        </div>
                    ))}
                    {hasCustomOption && (
                        <div className="border-t border-muted">
                            <div
                                ref={(el) => {
                                    optionRefs.current[allOptions.length] = el;
                                }}
                                className={`px-3 py-2 cursor-pointer flex items-center gap-2 text-sm text-primary ${highlightedIndex === allOptions.length
                                    ? 'bg-accent hover:bg-accent/80'
                                    : 'hover:bg-muted'
                                    }`}
                                onMouseDown={(e) => {
                                    e.preventDefault();
                                    e.stopPropagation();
                                    isClickingDropdownRef.current = true;
                                }}
                                onClick={(e) => {
                                    e.preventDefault();
                                    e.stopPropagation();
                                    handleSelect({ id: searchTerm, name: searchTerm, type: 'text' }, true);
                                }}
                                onMouseEnter={() => setHighlightedIndex(allOptions.length)}
                            >
                                <span className="font-medium">Add "{searchTerm}"</span>
                                <span className="text-xs text-muted-foreground">(Custom value)</span>
                            </div>
                        </div>
                    )}
                </>
            ) : (
                <div className="px-3 py-2">
                    <div className="text-sm text-muted-foreground">
                        No options found
                    </div>
                </div>
            )}
        </div>
    ) : null;

    return (
        <>
            <div ref={inputRef} className={`relative ${className}`}>
                <Input
                    placeholder={placeholder}
                    value={isOpen ? searchTerm : (selectedOption?.name || value)}
                    onChange={handleInputChange}
                    onFocus={handleInputFocus}
                    onClick={handleInputFocus}
                    onBlur={handleInputBlur}
                    onKeyDown={handleKeyDown}
                    disabled={disabled}
                    inputClassName="pr-10"
                />
                <ChevronDown
                    className={`absolute right-3 top-1/2 transform -translate-y-1/2 w-4 h-4 text-muted-foreground cursor-pointer transition-transform ${disabled ? 'opacity-50 cursor-not-allowed' : 'hover:text-muted-foreground/80'} ${isOpen ? 'rotate-180' : ''}`}
                    onClick={handleChevronClick}
                />
            </div>
            {typeof document !== 'undefined' && dropdownContent && createPortal(dropdownContent, document.body)}
        </>
    );
};
