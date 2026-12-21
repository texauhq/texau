/**
 * @fileoverview Onboarding API Service
 *
 * This module provides API functions for managing user onboarding flow.
 */

import { useApiClient } from '@/hooks/useApiClient';
import { useUsersApi } from './usersApi';
import {
    SubmitAnswerDto,
    SubmitAnswerResponse,
    GetAnswersResponse,
} from './types';

export const useOnboardingApi = () => {
    const { apiClient, isAuthReady } = useApiClient();
    const { updateCurrentUser } = useUsersApi();

    const submitAnswer = async (
        questionId: string,
        answerData: Omit<SubmitAnswerDto, 'userId' | 'questionId'>
    ): Promise<SubmitAnswerResponse> => {
        if (!isAuthReady) {
            throw new Error('Authentication is not ready');
        }

        const response = await apiClient.post<SubmitAnswerResponse>(
            `/onboarding/questionnaire/${questionId}`,
            answerData
        );

        return response.data;
    };

    const getAnswers = async (): Promise<GetAnswersResponse> => {
        if (!isAuthReady) {
            throw new Error('Authentication is not ready');
        }

        const response = await apiClient.get<GetAnswersResponse>(
            '/onboarding/questionnaire'
        );

        if (!response.data) {
            throw new Error('Failed to fetch onboarding answers');
        }

        return response.data;
    };

  const completeOnboarding = async (onboardingAnswers?: Record<string, unknown>) => {
        if (!isAuthReady) {
            throw new Error('Authentication is not ready');
        }

        return await updateCurrentUser({
            isOnboarded: true,
      ...(onboardingAnswers ? { onboardingAnswers } : {}),
        });
    };

    const submitMultiple = async (
        answers: Array<{
            questionId: string;
            answerData: Omit<SubmitAnswerDto, 'userId' | 'questionId'>;
        }>
    ): Promise<SubmitAnswerResponse[]> => {
        if (!isAuthReady) {
            throw new Error('Authentication is not ready');
        }

        const promises = answers.map(({ questionId, answerData }) =>
            submitAnswer(questionId, answerData)
        );
        return Promise.all(promises);
    };

    return {
        submitAnswer,
        getAnswers,
        completeOnboarding,
        submitMultiple,
        isAuthReady,
    };
};
