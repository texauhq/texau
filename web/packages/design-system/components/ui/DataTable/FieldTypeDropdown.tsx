import React, { useRef } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuSub, DropdownMenuSubContent, DropdownMenuSubTrigger, DropdownMenuTrigger } from '@repo/design-system/components/ui/dropdown-menu';
import { EllipsisVertical, Crown } from 'lucide-react';

/**
 * Represents a field type option in the dropdown menu.
 *
 * @interface FieldType
 * @property {string} value - Unique identifier for the field type option
 * @property {string} label - Display text shown in the dropdown menu
 * @property {React.ComponentType<any> | null} icon - React component for the icon, or null if no icon
 * @property {boolean} [isSeparator] - If true, renders a separator instead of a menu item
 * @property {FieldType[]} [submenu] - Array of nested field types for creating submenus
 * @property {string} [optionColor] - CSS color class name for styling the option text/icon
 * @property {string} [modalType] - Type identifier for opening a modal when this option is selected
 * @property {boolean} [isButton] - If true, renders as a button instead of a dropdown menu item
 * @property {'default' | 'destructive' | 'outline' | 'secondary' | 'ghost' | 'link'} [buttonVariant] - Button variant style when isButton is true
 * @property {string} [buttonClassName] - Additional CSS classes to apply to the button element
 * @property {boolean} [locked] - If true, the option is locked and requires upgrade to access
 * @property {string} [lockAction] - URL to navigate to when the lock icon is clicked (e.g., '/settings/billing')
 */
interface FieldType {
    value: string;
    label: string;
    icon?: React.ComponentType<any> | null;
    isSeparator?: boolean;
    submenu?: FieldType[];
    optionColor?: string;
    modalType?: string;
    isButton?: boolean;
    buttonVariant?: 'default' | 'destructive' | 'outline' | 'secondary' | 'ghost' | 'link';
    buttonClassName?: string;
    locked?: boolean;
    lockAction?: string;
    disabled?: boolean;
}

/**
 * Props for the FieldTypeDropdown component.
 *
 * @interface FieldTypeDropdownProps
 * @property {string} type - Current selected field type value
 * @property {(type: string, parentAction?: string) => void} onTypeChange - Callback invoked when a field type is selected. Receives the type value and optional parent action context.
 * @property {FieldType[]} fieldTypes - Array of field type options to display in the dropdown
 * @property {(modalType: string, data?: any, triggerElement?: HTMLElement) => void} [onModalOpen] - Optional callback to open a modal when a field type with modalType is selected
 * @property {React.ComponentType<any>} [triggerIcon] - Custom icon component for the dropdown trigger button. Defaults to EllipsisVertical.
 * @property {(flag: boolean) => void} [handleDropdownOpen] - Optional callback to notify parent when dropdown open state changes
 * @property {string} [columnType] - Optional column type identifier for context-specific behavior
 * @property {number} [rowCount] - Optional row count for run column options
 * @property {number} [credits] - Optional credits per row for run column options
 * @property {('first-10' | 'all') => void} [onRunColumn] - Optional callback for run column actions
 */
interface FieldTypeDropdownProps {
    type: string;
    onTypeChange: (type: string, parentAction?: string) => void;
    fieldTypes: FieldType[];
    onModalOpen?: (modalType: string, data?: any, triggerElement?: HTMLElement) => void;
    triggerIcon?: React.ComponentType<any>;
    handleDropdownOpen?: (flag: boolean) => void;
    columnType?: string;
    dotsColor?: string;
    rowCount?: number;
    credits?: number;
    onRunColumn?: (mode: 'first-10' | 'all', options?: { onlyEmpty?: boolean }) => void;
    /** Accessible name of the trigger button. */
    triggerLabel?: string;
    /** When set, the menu shows a Pin/Unpin column item. */
    onTogglePin?: () => void;
    pinned?: boolean;
}


/**
 * Recursively renders a menu item, handling separators, submenus, and regular items.
 * Supports nested submenus and tracks parent actions for context-aware behavior.
 * 
 * @param {FieldType} fieldType - The field type configuration to render
 * @param {(type: string, parentAction?: string) => void} onTypeChange - Callback when a field type is selected
 * @param {number} index - Index of the item in its parent array (used for unique keys)
 * @param {React.RefObject<HTMLButtonElement | null>} triggerRef - Reference to the dropdown trigger button for position calculations
 * @param {(modalType: string, data?: any, triggerElement?: HTMLElement) => void} [onModalOpen] - Optional callback to open modals
 * @param {string} [parentAction] - Parent action context for submenu items (e.g., 'insertColumnRight', 'insertColumnLeft')
 * @returns {React.ReactElement | null} The rendered menu item, submenu, separator, or null
 * 
 * @example
 * // Render a simple menu item
 * renderMenuItem({ value: 'text', label: 'Text', icon: TextIcon }, onTypeChange, 0, triggerRef);
 * 
 * // Render a submenu
 * renderMenuItem({ 
 *   value: 'insert', 
 *   label: 'Insert', 
 *   submenu: [{ value: 'insertColumnRight', label: 'Right' }] 
 * }, onTypeChange, 0, triggerRef);
 */
const renderMenuItem = (
    fieldType: FieldType,
    onTypeChange: (type: string, parentAction?: string) => void,
    index: number,
    triggerRef: React.RefObject<HTMLButtonElement | null>,
    onModalOpen?: (modalType: string, data?: any, triggerElement?: HTMLElement) => void,
    parentAction?: string // Track parent action for submenu items
) => {
    // Render separator if this is a separator item
    if (fieldType.isSeparator) {
        return <DropdownMenuSeparator key={`separator-${index}`} />;
    }

    const Icon = fieldType.icon;

    // If this item has a submenu, render it as a submenu trigger
    if (fieldType.submenu && fieldType.submenu.length > 0) {
        // Determine if this is an insert action that needs tracking
        const isInsertAction = fieldType.value === 'insertColumnRight' || fieldType.value === 'insertColumnLeft';
        const currentParentAction = isInsertAction ? fieldType.value : parentAction;

        return (
            <DropdownMenuSub key={fieldType.value}>
                <DropdownMenuSubTrigger className={`gap-2 ${fieldType.optionColor || ''}`}>
                    {Icon && <Icon className="w-3.5 h-3.5" />}
                    <span className={`text-sm font-light cursor-pointer ${fieldType.optionColor ? `text-${fieldType.optionColor}` : 'text-foreground'}`}>{fieldType.label}</span>
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent>
                    {fieldType.submenu.map((subItem, subIndex) =>
                        renderMenuItem(
                            subItem,
                            onTypeChange,
                            subIndex,
                            triggerRef,
                            onModalOpen,
                            currentParentAction // Pass parent action to submenu items
                        )
                    )}
                </DropdownMenuSubContent>
            </DropdownMenuSub>
        );
    }

    // Render regular menu item
    const handleClick = () => {
        // Prevent action if item is locked
        if (fieldType.locked) {
            return;
        }

        if (fieldType.modalType && onModalOpen) {
            // Capture trigger element and its position immediately
            const triggerElement = triggerRef.current;
            if (triggerElement) {
                const rect = triggerElement.getBoundingClientRect();

                // Create a mock element with the captured position
                const mockElement = {
                    getBoundingClientRect: () => rect,
                    tagName: triggerElement.tagName,
                    className: triggerElement.className
                } as HTMLElement;

                onModalOpen(fieldType.modalType, { fieldType, parentAction }, mockElement);
            } else {
                onModalOpen(fieldType.modalType, { fieldType, parentAction }, undefined);
            }
        } else {
            // Pass parent action to onTypeChange so we can detect insert context
            onTypeChange(fieldType.value, parentAction);
        }
    };

    // Handle lock icon click for upgrade navigation
    const handleLockClick = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (fieldType.lockAction) {
            window.location.href = fieldType.lockAction;
        }
    };

    // If item is locked, show with different styling and upgrade icon
    if (fieldType.locked) {
        return (
            <div
                key={`${fieldType.value}-${index}`}
                className="group relative flex items-center gap-2 px-2 py-2 text-sm text-muted-foreground cursor-not-allowed hover:bg-muted"
            >
                {Icon && <Icon size={12} className="text-muted-foreground" />}
                <span className="flex-1 font-light text-muted-foreground">{fieldType.label}</span>
                <Crown
                    size={12}
                    className="text-warning cursor-pointer"
                    onClick={handleLockClick}
                />
                <span
                    className="text-xs font-medium text-warning cursor-pointer hover:underline"
                    onClick={handleLockClick}
                >
                    Upgrade
                </span>
            </div>
        );
    }

    return (
        <DropdownMenuItem
            key={`${fieldType.value}-${index}`}
            onClick={handleClick}
            className={`gap-2 cursor-pointer  ${fieldType.optionColor || ''}`}
        >
            {Icon && <Icon size={12} className={fieldType.optionColor || ''} />}
            <span className={`text-sm font-light ${fieldType.optionColor ? `text-${fieldType.optionColor}` : 'text-foreground'}`}>{fieldType.label}</span>
        </DropdownMenuItem>
    );
};

/**
 * A dropdown component for selecting and managing field types in a data table.
 * Supports nested submenus, modal triggers, button-style items, and separators.
 * 
 * Features:
 * - Recursive submenu support for nested field type options
 * - Modal integration for complex field type configurations
 * - Button-style items for primary actions
 * - Separator support for visual grouping
 * - Parent action tracking for context-aware behavior (e.g., insert column operations)
 * 
 * @component
 * @param {FieldTypeDropdownProps} props - Component props
 * @param {string} props.type - Current selected field type value
 * @param {(type: string, parentAction?: string) => void} props.onTypeChange - Callback when field type changes
 * @param {FieldType[]} props.fieldTypes - Array of field type configurations
 * @param {(modalType: string, data?: any, triggerElement?: HTMLElement) => void} [props.onModalOpen] - Optional modal opener callback
 * @param {React.ComponentType<any>} [props.triggerIcon] - Custom trigger icon (defaults to EllipsisVertical)
 * @param {(flag: boolean) => void} [props.handleDropdownOpen] - Optional dropdown state change callback
 * @param {string} [props.columnType] - Optional column type for context-specific behavior
 * 
 * @returns {React.ReactElement} The rendered dropdown menu component
 * 
 * @example
 * ```tsx
 * <FieldTypeDropdown
 *   type="text"
 *   onTypeChange={(type) => console.log('Type changed:', type)}
 *   fieldTypes={[
 *     { value: 'text', label: 'Text', icon: TextIcon },
 *     { value: 'number', label: 'Number', icon: NumberIcon },
 *     { isSeparator: true },
 *     { 
 *       value: 'insert', 
 *       label: 'Insert Column', 
 *       submenu: [
 *         { value: 'insertColumnRight', label: 'Right' },
 *         { value: 'insertColumnLeft', label: 'Left' }
 *       ]
 *     }
 *   ]}
 * />
 * ```
 */
export const FieldTypeDropdown = ({ type: _type, onTypeChange, fieldTypes, onModalOpen, triggerIcon: TriggerIcon = EllipsisVertical, columnType: _columnType, dotsColor, rowCount: _rowCount = 0, credits: _credits = 0, onRunColumn: _onRunColumn, triggerLabel = 'Column options', onTogglePin, pinned }: FieldTypeDropdownProps) => {
    const triggerRef = useRef<HTMLButtonElement>(null);
    const openedModalRef = useRef(false);
    const [isOpen, setIsOpen] = React.useState(false);

    const handleModalOpen = (modalType: string, data?: any, triggerElement?: HTMLElement) => {
        openedModalRef.current = true;
        onModalOpen?.(modalType, data, triggerElement);
    };


    /**
     * Prevents event propagation when the dropdown trigger button is clicked.
     * This ensures the click doesn't bubble up to parent elements.
     * 
     * @param {React.MouseEvent<HTMLButtonElement>} event - The mouse event from the trigger button
     * @returns {void}
     */
    const handleTriggerClick = (event: React.MouseEvent<HTMLButtonElement>) => {
        event.stopPropagation();
    };

    // Separate buttons from regular menu items
    const buttonItems = fieldTypes.filter(item => item.isButton);
    const menuItems = fieldTypes.filter(item => !item.isButton);

    /**
     * Handles button click events for field type buttons.
     * Opens modals if configured, otherwise triggers type change, and closes the dropdown.
     * 
     * @param {FieldType} fieldType - The field type configuration that was clicked
     * @param {(type: string, parentAction?: string) => void} onTypeChange - Callback to change the field type
     * @param {(modalType: string, data?: any, triggerElement?: HTMLElement) => void} [onModalOpen] - Optional callback to open modals
     * @param {string} [parentAction] - Optional parent action context for nested actions
     * @returns {void}
     */
    const handleButtonClick = (
        fieldType: FieldType,
        onTypeChange: (type: string, parentAction?: string) => void,
        onModalOpen?: (modalType: string, data?: any, triggerElement?: HTMLElement) => void,
        parentAction?: string
    ) => {
        openedModalRef.current = true;
        if (fieldType.modalType && onModalOpen) {
            const triggerElement = triggerRef.current;
            if (triggerElement) {
                const rect = triggerElement.getBoundingClientRect();
                const mockElement = {
                    getBoundingClientRect: () => rect,
                    tagName: triggerElement.tagName,
                    className: triggerElement.className
                } as HTMLElement;
                onModalOpen(fieldType.modalType, { fieldType }, mockElement);
            } else {
                onModalOpen(fieldType.modalType, { fieldType }, undefined);
            }
        } else {
            onTypeChange(fieldType.value, parentAction);
        }
        setIsOpen(false);
    };

    return (
        <DropdownMenu open={isOpen} onOpenChange={setIsOpen}>
            <DropdownMenuTrigger asChild>
                <Button
                    ref={triggerRef}
                    variant="ghost"
                    size="sm"
                    className="relative flex size-7 shrink-0 items-center justify-center rounded p-0 after:absolute after:-inset-1 after:content-['']"
                    style={{ color: dotsColor || 'var(--foreground)' }}
                    aria-label={triggerLabel}
                    onClick={handleTriggerClick}
                >
                    <TriggerIcon className="size-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
                align="start"
                className="w-58"
                onCloseAutoFocus={(event) => {
                    if (openedModalRef.current) {
                        openedModalRef.current = false;
                        event.preventDefault();
                    }
                }}
            >
                {onTogglePin && (
                    <DropdownMenuItem onSelect={onTogglePin}>{pinned ? 'Unpin column' : 'Pin column'}</DropdownMenuItem>
                )}
                {/* Render buttons first */}
                {buttonItems.length > 0 && (
                    <>
                        {buttonItems.map((fieldType, index) => {
                            const Icon = fieldType.icon;
                            const buttonVariant = fieldType.buttonVariant || 'default';
                            const isRunActionButton = fieldType.value === 'runColumn' || fieldType.value === 'rerunColumn';

                            // Render run/rerun column as disabled/faded when explicitly disabled
                            if (isRunActionButton && fieldType.disabled) {
                                return (
                                    <div key={`button-${fieldType.value}-${index}`} className='p-1'>
                                        <Button
                                            variant={fieldType.buttonVariant || 'default'}
                                            size="sm"
                                            disabled
                                            className={`w-full flex items-center justify-center gap-1 cursor-not-allowed opacity-40 ${fieldType.buttonClassName || ''}`}
                                        >
                                            {Icon && <Icon className="w-3.5 h-3.5" />}
                                            <span className="text-sm font-medium">{fieldType.label}</span>
                                        </Button>
                                    </div>
                                );
                            }

                            return (
                                <div key={`button-${fieldType.value}-${index}`} className='p-1'>
                                    <Button
                                        type="button"
                                        variant={buttonVariant}
                                        size="sm"
                                        className={`w-full flex items-center justify-center gap-1 ${fieldType.buttonClassName || ''}`}
                                        onClick={() => handleButtonClick(fieldType, onTypeChange, onModalOpen ? handleModalOpen : undefined)}
                                    >
                                        {Icon && <Icon className="w-3.5 h-3.5" />}
                                        <span className="text-sm font-medium">{fieldType.label}</span>
                                    </Button>
                                </div>
                            );
                        })}
                        {menuItems.length > 0 && <DropdownMenuSeparator />}
                    </>
                )}
                {/* Render regular menu items */}
                {menuItems.map((fieldType, index) => renderMenuItem(fieldType, onTypeChange, index, triggerRef, onModalOpen ? handleModalOpen : undefined))}
            </DropdownMenuContent>
        </DropdownMenu>
    );
};
