/**
 * @fileoverview Onboarding Questions Constants
 *
 * This module defines the static onboarding questions presented to users
 * during their initial setup flow. Questions are stored on the frontend,
 * while only answers are persisted to the backend.
 */

import { MapPin, BarChart3, Code, Target, UserPlus, Search } from 'lucide-react';
import { OnboardingQuestion } from '@/services/types';

/**
 * Step 1: Work Preference Question
 * Determines how the user prefers to work with the platform
 */
export const WORK_PREFERENCE_QUESTION: OnboardingQuestion = {
    id: 'work_preference',
    type: 'text',
    text: 'How do you prefer to work?',
    description: "Select one. We'll build your first automation together, right now.",
    required: true,
    options: [
        {
            value: 'strategist',
            label: 'The Strategist',
            description: 'Give me simple, one-click templates that are proven to work.',
            icon: 'MapPin',
            iconColor: 'text-success',
        },
        {
            value: 'growth-hacker',
            label: 'The Growth Hacker',
            description: 'I want to connect my apps and customize workflows.',
            icon: 'BarChart3',
            iconColor: 'text-pink-400',
        },
        {
            value: 'builder',
            label: 'The Builder',
            description: 'Give me full control to build powerful automations from scratch.',
            icon: 'Code',
            iconColor: 'text-primary',
        },
    ],
};

/**
 * Step 2: Primary Mission Question
 * Identifies the user's main goal for using the platform
 */
export const PRIMARY_MISSION_QUESTION: OnboardingQuestion = {
    id: 'primary_mission',
    type: 'text',
    text: "What's your primary mission today?",
    description: "Select one. We'll build your first automation together, right now.",
    required: true,
    options: [
        {
            value: 'find-decision-makers',
            label: 'Find Decision-Makers',
            description: 'Turn a list of companies into a list of qualified contacts.',
            icon: 'Target',
            iconColor: 'text-success',
        },
        {
            value: 'enrich-existing-list',
            label: 'Enrich an Existing List',
            description: 'Add verified emails, phone numbers, and more to your leads.',
            icon: 'UserPlus',
            iconColor: 'text-pink-400',
        },
        {
            value: 'discover-new-leads',
            label: 'Discover New Leads',
            description: 'Find prospects based on keywords or titles.',
            icon: 'Search',
            iconColor: 'text-primary',
        },
    ],
};

/**
 * All onboarding questions in order
 */
export const ONBOARDING_QUESTIONS: OnboardingQuestion[] = [
    WORK_PREFERENCE_QUESTION,
    PRIMARY_MISSION_QUESTION,
];

/**
 * Total number of onboarding steps
 */
export const TOTAL_ONBOARDING_STEPS = ONBOARDING_QUESTIONS.length;

/**
 * Icon component mapping for dynamic icon rendering
 */
export const ICON_MAP = {
    MapPin,
    BarChart3,
    Code,
    Target,
    UserPlus,
    Search,
} as const;
