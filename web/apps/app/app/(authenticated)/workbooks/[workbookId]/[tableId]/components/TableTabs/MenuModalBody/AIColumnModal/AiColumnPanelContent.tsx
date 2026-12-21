'use client';

import { useRef, useState } from 'react';
import type { PromptDetail, TableColumn } from '@/services/types';
import { AIColumnModal } from './index';
import { PromptSelectionModal } from './PromptSelectionModal';

export interface AiColumnPanelContentProps {
    onClose: () => void;
    onSuccess: () => void;
    tableId: string;
    tableColumns: TableColumn[];
    sampleRowData?: Record<string, any>;
    sampleRowId?: string;
}

/**
 * Hosts the AI column creation flow (template selection -> configure) inline in a
 * side panel, replacing what used to be two independently-opened Dialogs.
 */
export const AiColumnPanelContent: React.FC<AiColumnPanelContentProps> = ({
    onClose,
    onSuccess,
    tableId,
    tableColumns,
    sampleRowData,
    sampleRowId,
}) => {
    const [step, setStep] = useState<'select' | 'configure'>('select');
    const [selectedPromptData, setSelectedPromptData] = useState<PromptDetail | null>(null);
    const isColumnCreatedRef = useRef(false);

    const handleSelectTemplate = (promptDetail: PromptDetail) => {
        isColumnCreatedRef.current = false;
        setSelectedPromptData(promptDetail);
        setStep('configure');
    };

    const handleCreateNew = () => {
        setSelectedPromptData(null);
        setStep('configure');
    };

    const handleBackToTemplates = () => {
        setStep('select');
    };

    const handleConfigureClose = () => {
        if (isColumnCreatedRef.current) {
            isColumnCreatedRef.current = false;
            setSelectedPromptData(null);
            onClose();
            return;
        }
        if (selectedPromptData?.source === 'system') {
            handleBackToTemplates();
        } else {
            setSelectedPromptData(null);
            onClose();
        }
    };

    if (step === 'select') {
        return (
            <PromptSelectionModal
                isOpen
                onClose={onClose}
                onSelectTemplate={handleSelectTemplate}
                onCreateNew={handleCreateNew}
            />
        );
    }

    return (
        <AIColumnModal
            isOpen
            onClose={handleConfigureClose}
            tableId={tableId}
            tableColumns={tableColumns}
            onSuccess={() => {
                isColumnCreatedRef.current = true;
                setStep('select');
                setSelectedPromptData(null);
                onSuccess();
                onClose();
            }}
            promptData={selectedPromptData}
            sampleRowData={sampleRowData}
            sampleRowId={sampleRowId}
            onBackToTemplates={handleBackToTemplates}
        />
    );
};
