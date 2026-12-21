'use client';

import React, { createContext, useContext, useState, useEffect, ReactNode } from 'react';
import { useUsersApi, type User } from '@/services/usersApi';

interface UserContextType {
    user: User | null;
    isLoading: boolean;
    error: string | null;
    refetchUser: () => Promise<void>;
    isUserLoaded: boolean;
}

const UserContext = createContext<UserContextType | undefined>(undefined);

interface UserProviderProps {
    children: ReactNode;
}

export const UserProvider = ({ children }: UserProviderProps) => {
    const [user, setUser] = useState<User | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [isUserLoaded, setIsUserLoaded] = useState(false);

    const { getCurrentUser, isAuthReady } = useUsersApi();

    const fetchUser = async () => {
        if (!isAuthReady) return;

        try {
            setIsLoading(true);
            setError(null);

            const response = await getCurrentUser();
            setUser(response.data);
            setIsUserLoaded(true);

        } catch (err) {
            console.error('Failed to fetch user:', err);
            setError(err instanceof Error ? err.message : 'Failed to fetch user');
        } finally {
            setIsLoading(false);
        }
    };

    const refetchUser = async () => {
        await fetchUser();
    };

    useEffect(() => {
        fetchUser();
    }, [isAuthReady]);

    const value: UserContextType = {
        user,
        isLoading,
        error,
        refetchUser,
        isUserLoaded,
    };

    return (
        <UserContext.Provider value={value}>
            {children}
        </UserContext.Provider>
    );
};

export const useUser = (): UserContextType => {
    const context = useContext(UserContext);
    if (context === undefined) {
        throw new Error('useUser must be used within a UserProvider');
    }
    return context;
};
