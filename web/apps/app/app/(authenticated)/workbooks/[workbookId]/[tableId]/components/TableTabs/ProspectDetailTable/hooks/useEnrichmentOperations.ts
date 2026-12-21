import { useCallback, useState } from "react";

export function useEnrichmentOperations(getColumnsLength: () => number) {
    const [enrichmentDataSemanticType, setEnrichmentDataSemanticType] = useState<string | undefined>(undefined);
    const [enrichmentColumnOrder, setEnrichmentColumnOrder] = useState<number | undefined>(undefined);
    const [enrichmentRequestId, setEnrichmentRequestId] = useState(0);

    const handleOpenAddEnrichment = useCallback((dataSemanticType?: string, columnOrder?: number) => {
        setEnrichmentDataSemanticType(dataSemanticType);
        setEnrichmentColumnOrder(columnOrder);
        setEnrichmentRequestId(id => id + 1);
    }, []);

    const openAddEnrichmentFromHeader = useCallback(() => {
        const columnsLength = getColumnsLength();
        handleOpenAddEnrichment(undefined, columnsLength + 1);
    }, [getColumnsLength, handleOpenAddEnrichment]);

    return {
        enrichmentDataSemanticType,
        setEnrichmentDataSemanticType,
        enrichmentColumnOrder,
        setEnrichmentColumnOrder,
        enrichmentRequestId,
        handleOpenAddEnrichment,
        openAddEnrichmentFromHeader,
    };
}

