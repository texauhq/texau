/**
 * Sub-Category (Tags) Configuration
 *
 * This file defines the tags used for filtering actions within categories.
 * The 'key' field is sent as the 'tags' query parameter to the API.
 */

export interface SubCategory {
    /** The tag key sent to the API */
    key: string;           // e.g., 'find_email', 'find_number'
    /** Display label shown in the UI */
    label: string;         // e.g., 'Find Email', 'Find Number'
    /** Links to main category */
    categoryKey: string;   // e.g., 'enrichment', 'integration', 'crm'
    icon?: string;
    description?: string;
}

/**
 * Tags configuration for filtering actions
 * Only tags with at least 1 available action will be displayed in the UI
 */
export const SUB_CATEGORIES: Record<string, SubCategory[]> = {
    all: [
        { key: 'texau', label: 'TexAu', categoryKey: 'all' },
    ],
    enrichment: [
        { key: 'texau', label: 'TexAu', categoryKey: 'enrichment' },
        { key: 'find_email', label: 'Find Email', categoryKey: 'enrichment' },
        { key: 'find_number', label: 'Find Number', categoryKey: 'enrichment' },
        { key: 'tools', label: 'Tools', categoryKey: 'enrichment' },
        { key: 'enrich_person', label: 'Enrich Person', categoryKey: 'enrichment' },
        { key: 'enrich_company', label: 'Enrich Company', categoryKey: 'enrichment' },
    ],
    integration: [
        { key: 'campaign', label: 'Campaign', categoryKey: 'integration' },
    ],
    crm: [
        { key: 'zoho', label: 'Zoho', categoryKey: 'crm' },
        { key: 'pipedrive', label: 'Pipedrive', categoryKey: 'crm' },
        { key: 'hubspot', label: 'HubSpot', categoryKey: 'crm' },
        { key: 'gohighlevel', label: 'LeadConnector', categoryKey: 'crm' },
        { key: 'apollo', label: 'Apollo', categoryKey: 'crm' },
        { key: 'reply', label: 'Reply', categoryKey: 'crm' },
        { key: 'contact', label: 'Contact', categoryKey: 'crm' },
        { key: 'deal', label: 'Deal', categoryKey: 'crm' },
        { key: 'lead', label: 'Lead', categoryKey: 'crm' },
        { key: 'company', label: 'Company', categoryKey: 'crm' },
    ],
};

/**
 * Helper function to get only sub-categories that have at least 1 action available
 * This prevents showing empty tags in the UI
 *
 * @param categoryKey - The category key (e.g., 'enrichment', 'integration', 'crm')
 * @param actions - Array of actions to check against
 * @returns Array of sub-categories that have at least 1 matching action
 */
export function getAvailableSubCategories(
    categoryKey: string,
    actions: any[]
): SubCategory[] {
    const allSubCategories = SUB_CATEGORIES[categoryKey] || [];

    // Filter to only show sub-categories that have at least 1 action
    return allSubCategories.filter(sub =>
        actions.some(action => {
            const actionTags = action.actionLabels?.tags || [];
            const actionCategories = action.actionLabels?.categories || [];
            return actionTags.includes(sub.key) || actionCategories.includes(sub.key);
        })
    );
}
