'use client';

import { resolveAssetUrl } from '@/lib/publicUrls';
import { type ReactNode, useState } from 'react';

const DEFAULT_SIZE = 16;

type AssetIconProps = {
  /** Icon URL as the seed data stores it. Empty or missing shows the fallback. */
  readonly src: string | null | undefined;
  /** Use "" when the icon sits next to text that already names it. */
  readonly alt: string;
  readonly className?: string;
  /** Intrinsic size in px, kept even when className sets the rendered size. */
  readonly width?: number;
  readonly height?: number;
  /** Shown when there is no URL or the image fails to load. */
  readonly fallback?: ReactNode;
};

// An icon from seed data. The URL goes through resolveAssetUrl, and a missing
// or broken image gives way to the caller's own fallback instead of a broken icon.
// Icons are small and sit in lists and menus, so they load lazily and decode off
// the main thread. Width and height always have a value so the browser reserves
// the space before the image arrives.
export function AssetIcon({
  src,
  alt,
  className,
  width = DEFAULT_SIZE,
  height = DEFAULT_SIZE,
  fallback = null,
}: AssetIconProps) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!src || failedSrc === src) {
    return <>{fallback}</>;
  }
  return (
    <img
      src={resolveAssetUrl(src)}
      alt={alt}
      width={width}
      height={height}
      className={className}
      loading="lazy"
      decoding="async"
      referrerPolicy="no-referrer"
      onError={() => setFailedSrc(src)}
    />
  );
}
