import type * as React from "react"

import { cn } from "@repo/design-system/lib/utils"

interface SectionHeadingProps extends React.ComponentProps<"div"> {
  title: string
}

function SectionHeading({ title, className, ...props }: SectionHeadingProps) {
  return (
    <div
      data-slot="section-heading"
      className={cn("mb-4 flex items-center gap-4", className)}
      {...props}
    >
      <h2 className="whitespace-nowrap font-semibold text-muted-foreground text-xs uppercase leading-[145%] tracking-wide">
        {title}
      </h2>
      <div className="h-px flex-1 bg-border" />
    </div>
  )
}

export { SectionHeading }
