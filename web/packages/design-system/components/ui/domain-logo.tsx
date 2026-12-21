/**
 * Domain Logo Component
 * 
 * Displays a company logo fetched from the Clearbit/Apistemic API.
 * Used in table cells to show logos for domain/URL columns.
 * 
 * Features:
 * - Automatic error handling with graceful fallback
 * - Configurable size
 * - Optimized for table cell display
 */

'use client';

import React, { useState } from 'react';
import { cn } from '../../lib/utils';

export interface DomainLogoProps {
  /**
   * The domain to fetch the logo for (e.g., "google.com")
   */
  domain: string;
  /**
   * Size of the logo in pixels (width and height)
   * @default 16
   */
  size?: number;
  /**
   * Additional CSS classes
   */
  className?: string;
  /**
   * Alt text for accessibility
   * @default ""
   */
  alt?: string;
}

/**
 * Domain Logo Component
 * 
 * Fetches and displays a company logo from the Clearbit/Apistemic API.
 * Falls back gracefully if the logo cannot be loaded.
 */
export const DomainLogo = React.forwardRef<HTMLImageElement, DomainLogoProps>(
  ({ domain, size = 16, className, alt = '' }, ref) => {
    const [hasError, setHasError] = useState(false);

    // Render empty span if there's an error or no domain to avoid unmounting
    if (hasError || !domain) {
      return <span ref={ref as React.Ref<HTMLSpanElement>} style={{ width: size, height: size }} />;
    }

    return (
      <img
        ref={ref}
        src={`https://logos-api.apistemic.com/domain:${domain}`}
        alt={alt}
        width={size}
        height={size}
        className={cn('shrink-0  object-contain', className)}
        onError={() => setHasError(true)}
      />
    );
  }
);

DomainLogo.displayName = 'DomainLogo';
