"use client";

import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { DialogHeader, DialogTitle } from "@repo/design-system/components/ui/dialog";

const STEPS = [
    "Starting import...",
    "Fetching columns...",
    "Loading rows...",
] as const;

const STEP_DURATIONS_MS = [2500, 3000] as const;

export const ImportingStep = () => {
    const [stepIndex, setStepIndex] = useState(0);

    useEffect(() => {
        if (stepIndex >= STEP_DURATIONS_MS.length) return;

        const timeoutId = setTimeout(() => {
            setStepIndex((prev) => Math.min(prev + 1, STEPS.length - 1));
        }, STEP_DURATIONS_MS[stepIndex]);

        return () => clearTimeout(timeoutId);
    }, [stepIndex]);

    return (
        <>
            <DialogHeader>
                <DialogTitle>Import in progress</DialogTitle>
            </DialogHeader>

            <div className="flex flex-col items-center justify-center gap-4 py-10">
                <div className="rounded-full bg-primary/10 p-3">
                    <Loader2 className="h-7 w-7 animate-spin text-primary" />
                </div>

                <p
                    className="min-h-[24px] text-center font-light text-foreground text-sm leading-[145%] transition-opacity duration-300"
                    key={stepIndex}
                    role="status"
                    aria-live="polite"
                    aria-atomic="true"
                >
                    {STEPS[stepIndex]}
                </p>
            </div>
        </>
    );
};
