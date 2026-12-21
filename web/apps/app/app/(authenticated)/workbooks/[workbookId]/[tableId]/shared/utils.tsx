import { useTruncation } from "./hooks";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@repo/design-system/components/ui/tooltip";
import Link from "next/link";

export const TruncatedText = ({ text, className = "" }: { text: string; className?: string }) => {
    const { ref, isTruncated } = useTruncation();

    return (
        <TooltipProvider>
            <Tooltip>
                <TooltipTrigger asChild >
                    <span ref={ref} className={`truncate ${className}`
                    }>
                        {text}
                    </span>
                </TooltipTrigger>
                {
                    isTruncated && (
                        <TooltipContent>
                            <p>{text}</p>
                        </TooltipContent>
                    )
                }
            </Tooltip>
        </TooltipProvider>
    );
};

// Component for truncated link with conditional tooltip
export const TruncatedLink = ({ href, text, className = "" }: { href: string; text: string; className?: string }) => {
    const { ref, isTruncated } = useTruncation<HTMLAnchorElement>();

    return (
        <TooltipProvider>
            <Tooltip>
                <TooltipTrigger asChild >
                    <Link ref={ref} href={href} target="_blank" className={`hover:underline truncate ${className}`
                    }>
                        {text}
                    </Link>
                </TooltipTrigger>
                {
                    isTruncated && (
                        <TooltipContent>
                            <p>{text}</p>
                        </TooltipContent>
                    )
                }
            </Tooltip>
        </TooltipProvider>
    );
};
