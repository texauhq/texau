import type { TableColumn } from '@/services/types';

/**
 * Generates a unique display name for a column by appending a sequence number
 * if the name already exists in the table.
 *
 * @param baseName - The desired display name.
 * @param existingColumns - Current columns in the table to check for duplicates.
 * @returns A unique display name (e.g., "My Column 2").
 */
export const generateUniqueDisplayName = (baseName: string, existingColumns: TableColumn[]): string => {
    const existingDisplayNames = existingColumns
        .map(col => col.displayName)
        .filter((name): name is string => !!name && name.trim().length > 0);

    if (!existingDisplayNames.includes(baseName)) {
        return baseName;
    }

    const escapedBaseName = baseName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

    const matchingNames = existingDisplayNames.filter((name: string) => {
        if (name === baseName) return true;
        const match = name.match(new RegExp(`^${escapedBaseName}\\s+(\\d+)$`));
        return !!match;
    });

    if (matchingNames.length === 0) {
        return baseName;
    }

    const numbers = matchingNames
        .map(name => {
            if (name === baseName) return 0;
            const match = name.match(new RegExp(`^${escapedBaseName}\\s+(\\d+)$`));
            return match ? parseInt(match[1], 10) : -1;
        })
        .filter(num => num >= 0)
        .sort((a, b) => a - b);

    for (let i = 0; i < numbers.length; i++) {
        if (numbers[i] !== i) {
            return i === 0 ? baseName : `${baseName} ${i}`;
        }
    }

    return `${baseName} ${numbers.length}`;
};

/**
 * Maps frontend display types (from JSON schema) to the backend API data types.
 * Handles 'string' → 'text' and 'array' → 'json' normalization for processor columns.
 */
export const mapSchemaTypeToDataType = (type: string): string => {
    if (type === 'string') {
        return 'text';
    }
    if (type === 'array') {
        return 'json';
    }
    return type;
};
