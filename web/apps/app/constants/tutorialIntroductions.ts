/**
 * @fileoverview Tutorial Introduction Messages
 *
 * This module defines personalized introduction messages for the tutorial page
 * based on the user's selected role (work preference) and goal (primary mission).
 * Each combination provides an educational, contextual introduction that helps
 * users understand how the templates are curated for their specific needs.
 */

/**
 * Role values from onboarding questions
 */
type Role = "strategist" | "growth-hacker" | "builder";

/**
 * Goal values from onboarding questions
 */
type Goal = "find-decision-makers" | "enrich-existing-list" | "discover-new-leads";

/**
 * Introduction message mapping
 * Key format: `${role}_${goal}`
 */
export const INTRODUCTION_MAP: Record<string, string> = {
  // Strategist combinations
  "strategist_find-decision-makers":
    "As a Strategist focused on finding decision-makers, these curated templates will help you turn company lists into qualified contacts with simple, proven workflows. Each template is designed to be straightforward and effective, requiring minimal setup to deliver results.",

  "strategist_enrich-existing-list":
    "As a Strategist looking to enrich your existing data, these templates provide simple, one-click solutions to add verified emails, phone numbers, and additional insights to your leads. These proven workflows require minimal configuration and deliver reliable results.",

  "strategist_discover-new-leads":
    "As a Strategist seeking to discover new leads, these templates offer straightforward, proven approaches to find prospects based on keywords, titles, and specific criteria. Each template is designed for simplicity and effectiveness with minimal setup required.",

  // Growth Hacker combinations
  "growth-hacker_find-decision-makers":
    "As a Growth Hacker focused on finding decision-makers, these templates will help you turn company lists into qualified contacts through customizable workflows. Connect your apps and tailor these automations to match your specific growth strategies and data requirements.",

  "growth-hacker_enrich-existing-list":
    "As a Growth Hacker looking to enrich your data, these templates will help you add verified emails, phone numbers, and insights to your existing leads through customizable workflows. Integrate with your tools and adapt these automations to fit your growth objectives.",

  "growth-hacker_discover-new-leads":
    "As a Growth Hacker seeking to discover new leads, these templates provide flexible workflows to find prospects based on keywords, titles, and criteria. Connect your apps and customize these automations to align with your growth hacking strategies and data needs.",

  // Builder combinations
  "builder_find-decision-makers":
    "As a Builder focused on finding decision-makers, these powerful templates provide you with full control to transform company lists into qualified contacts. Customize and extend these workflows to build sophisticated automations that match your exact requirements and technical needs.",

  "builder_enrich-existing-list":
    "As a Builder looking to enrich your existing data, these templates give you complete control to add verified emails, phone numbers, and comprehensive insights to your leads. Build upon these foundations to create powerful, customized automations tailored to your specific use cases.",

  "builder_discover-new-leads":
    "As a Builder seeking to discover new leads, these powerful templates provide you with full control to find prospects based on specific keywords, titles, and criteria. Customize and extend these workflows to build sophisticated lead discovery automations that match your exact requirements.",
};

/**
 * Default introduction message when role/goal data is not available
 */
export const DEFAULT_INTRODUCTION =
  "Let's build your first automation together. These templates are curated to help you get started quickly. Select a template below to begin creating your workflow:";

/**
 * Role display labels mapping
 */
export const ROLE_LABELS: Record<string, string> = {
  strategist: "The Strategist",
  "growth-hacker": "The Growth Hacker",
  builder: "The Builder",
};

/**
 * Goal display labels mapping
 */
export const GOAL_LABELS: Record<string, string> = {
  "find-decision-makers": "Find Decision-Makers",
  "enrich-existing-list": "Enrich an Existing List",
  "discover-new-leads": "Discover New Leads",
};

/**
 * Get display label for role
 * @param role - Role value from onboarding
 * @returns Display label or undefined
 */
export const getRoleLabel = (role?: string): string | undefined => {
  if (!role) return undefined;
  return ROLE_LABELS[role];
};

/**
 * Get display label for goal
 * @param goal - Goal value from onboarding
 * @returns Display label or undefined
 */
export const getGoalLabel = (goal?: string): string | undefined => {
  if (!goal) return undefined;
  return GOAL_LABELS[goal];
};

/**
 * Get personalized introduction based on role and goal
 * @param role - User's selected work preference (strategist, growth-hacker, builder)
 * @param goal - User's selected primary mission (find-decision-makers, enrich-existing-list, discover-new-leads)
 * @returns Personalized introduction message or default fallback
 */
export const getPersonalizedIntroduction = (role?: string, goal?: string): string => {
  if (!role || !goal) {
    return DEFAULT_INTRODUCTION;
  }

  const key = `${role}_${goal}`;
  return INTRODUCTION_MAP[key] || DEFAULT_INTRODUCTION;
};
