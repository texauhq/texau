/**
 * Mock function to simulate paginated data fetching from an API
 * This function generates mock data with continuous indexing across pages
 * 
 * @param page - The current page number (1-based)
 * @param pageSize - Number of items per page (default: 20)
 * @param searchTerm - Optional search term to filter data
 * @returns Promise containing paginated data, hasMore flag, and total pages
 */

export const mockFetchPaginatedData = async (page: number, pageSize: number = 20, searchTerm?: string): Promise<{
    data: any[];
    hasMore: boolean;
    totalPages: number;
}> => {
    // Simulate real API delay for realistic loading experience
    await new Promise(resolve => setTimeout(resolve, 1000));

    // Calculate pagination indices
    const startIndex = (page - 1) * pageSize; // Starting index for current page
    const endIndex = startIndex + pageSize;   // Ending index for current page
    const totalItems = 1000; // Total number of items in the dataset (for virtualization testing)
    const totalPages = Math.ceil(totalItems / pageSize); // Calculate total number of pages

    // Generate all mock data first (for search filtering)
    const allMockData = Array.from({ length: totalItems }, (_, itemIndex) => ({
        id: itemIndex + 1,
        name: {
            name: `John Doe ${itemIndex + 1}`,
            avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=${itemIndex + 1}`
        },
        email: `john.doe${itemIndex + 1}@example.com`,
        company_name: `Company ${itemIndex + 1}`,
        role: ['Software Engineer', 'Product Manager', 'Designer', 'Marketing Manager', 'Sales Representative', 'Data Analyst', 'DevOps Engineer', 'UX Designer'][itemIndex % 8],
        website: `https://company${itemIndex + 1}.com`
    }));

    // Apply search filter if searchTerm is provided
    let filteredData = allMockData;
    if (searchTerm && searchTerm.trim()) {
        const searchLower = searchTerm.toLowerCase();
        filteredData = allMockData.filter(item =>
            item.name.name.toLowerCase().includes(searchLower) ||
            item.email.toLowerCase().includes(searchLower) ||
            item.company_name.toLowerCase().includes(searchLower) ||
            item.role.toLowerCase().includes(searchLower) ||
            item.website.toLowerCase().includes(searchLower)
        );
    }

    // Apply pagination to filtered data
    const paginatedData = filteredData.slice(startIndex, startIndex + pageSize);
    const filteredTotalItems = filteredData.length;
    const filteredTotalPages = Math.ceil(filteredTotalItems / pageSize);

    // Return pagination metadata and data
    return {
        data: paginatedData,                    // Array of mock data items
        hasMore: page < filteredTotalPages,     // Boolean indicating if more pages exist
        totalPages: filteredTotalPages,         // Total number of pages available
    };
}

/**
 * Static mock data array for testing and development
 * Contains 200 items with sequential IDs and mock content
 * Used when pagination is not needed or for initial data loading
 */
export const mockData = Array.from({ length: 200 }, (_, index) => ({
    id: index + 1, // Sequential ID from 1 to 200
    name: {
        name: `John Doe ${index + 1}`, // Unique name for each item
        avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=${index + 1}` // Unique avatar using DiceBear API
    },
    email: `john.doe${index + 1}@example.com`, // Unique email for each item
    company_name: `Company ${index + 1}`, // Unique company name
    // Rotate through predefined roles using modulo operator (8 different roles)
    role: ['Software Engineer', 'Product Manager', 'Designer', 'Marketing Manager', 'Sales Representative', 'Data Analyst', 'DevOps Engineer', 'UX Designer'][index % 8],
    website: `https://company${index + 1}.com` // Unique website URL
}));
