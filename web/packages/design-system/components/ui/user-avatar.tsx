import type * as React from "react"

import { Avatar, AvatarFallback, AvatarImage } from "@repo/design-system/components/ui/avatar"
import { cn } from "@repo/design-system/lib/utils"

interface UserAvatarProps extends React.ComponentProps<typeof Avatar> {
  imageUrl?: string | null
  /**
   * Whether the user has actually uploaded a photo. Clerk (and similar providers) always
   * return a placeholder image URL even when no photo is set, so `imageUrl` alone can't be
   * used to decide whether to show the image vs. the initials fallback.
   */
  hasImage?: boolean
  firstName?: string | null
  lastName?: string | null
  /** Overrides the computed firstName/lastName initials, e.g. for an email-based fallback. */
  initials?: string
  /** Alt text for the image; defaults to the initials. */
  alt?: string
  /** Font size class for the initials fallback; scale this with the avatar's size. Defaults to `text-sm`. */
  fallbackClassName?: string
}

function getInitials(firstName?: string | null, lastName?: string | null) {
  const first = firstName?.[0] || ""
  const last = lastName?.[0] || ""
  return `${first}${last}`.toUpperCase() || "U"
}

function UserAvatar({
  imageUrl,
  hasImage,
  firstName,
  lastName,
  initials: initialsProp,
  alt,
  className,
  fallbackClassName,
  ...props
}: UserAvatarProps) {
  const initials = initialsProp || getInitials(firstName, lastName)

  return (
    <Avatar className={className} {...props}>
      {hasImage && imageUrl && <AvatarImage src={imageUrl} alt={alt || initials} />}
      <AvatarFallback className={cn("bg-primary font-bold text-primary-foreground text-sm", fallbackClassName)}>
        {initials}
      </AvatarFallback>
    </Avatar>
  )
}

export { UserAvatar }
