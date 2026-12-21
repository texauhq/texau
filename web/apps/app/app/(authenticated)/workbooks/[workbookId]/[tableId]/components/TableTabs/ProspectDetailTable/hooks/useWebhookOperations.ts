import { useCallback, useState } from "react";

export function useWebhookOperations() {
    const [isIncomingWebhookModalOpen, setIsIncomingWebhookModalOpen] = useState(false);
    const [isOutgoingWebhookModalOpen, setIsOutgoingWebhookModalOpen] = useState(false);
    const [isWebhookTypeSelectionOpen, setIsWebhookTypeSelectionOpen] = useState(false);

    const handleOpenWebhooks = useCallback(() => {
        setIsWebhookTypeSelectionOpen(true);
    }, []);

    return {
        isIncomingWebhookModalOpen,
        setIsIncomingWebhookModalOpen,
        isOutgoingWebhookModalOpen,
        setIsOutgoingWebhookModalOpen,
        isWebhookTypeSelectionOpen,
        setIsWebhookTypeSelectionOpen,
        handleOpenWebhooks,
    };
}

