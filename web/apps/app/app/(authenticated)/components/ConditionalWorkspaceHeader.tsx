'use client';

import React from 'react';
import { WorkspaceHeader } from './WorkspaceHeader';
import { useHeader } from './HeaderContext';

export const ConditionalWorkspaceHeader = () => {
    const { rightSection, customHeader } = useHeader();

    // If custom header is provided, render it; otherwise render default WorkspaceHeader
    if (customHeader) {
        return <>{customHeader}</>;
    }

    return <WorkspaceHeader rightSection={rightSection} />;
};
