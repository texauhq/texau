'use client';

import React, { createContext, useContext, useState, ReactNode } from 'react';

interface HeaderContextType {
    rightSection: ReactNode | null;
    setRightSection: (section: ReactNode | null) => void;
    customHeader: ReactNode | null;
    setCustomHeader: (header: ReactNode | null) => void;
}

const HeaderContext = createContext<HeaderContextType | undefined>(undefined);

export const HeaderProvider = ({ children }: { children: ReactNode }) => {
    const [rightSection, setRightSection] = useState<ReactNode | null>(null);
    const [customHeader, setCustomHeader] = useState<ReactNode | null>(null);

    return (
        <HeaderContext.Provider value={{ rightSection, setRightSection, customHeader, setCustomHeader }}>
            {children}
        </HeaderContext.Provider>
    );
};

export const useHeader = () => {
    const context = useContext(HeaderContext);
    if (context === undefined) {
        throw new Error('useHeader must be used within a HeaderProvider');
    }
    return context;
};
