/**
 * Configuration for routes that should skip the default layout components
 * (sidebar and header)
 */
export const ROUTES_WITHOUT_LAYOUT = ['/onboarding', '/landing'] as const;

/**
 * Check if a route should skip the layout (sidebar and header)
 * @param pathname - The current pathname
 * @returns true if the route should skip layout components
 */
export const shouldSkipLayout = (pathname: string): boolean => {
  return ROUTES_WITHOUT_LAYOUT.some(
    (route) => pathname === route || pathname.startsWith(`${route}/`)
  );
};
