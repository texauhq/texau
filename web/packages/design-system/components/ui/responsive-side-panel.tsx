'use client';

import { Sheet, SheetContent, SheetTitle } from './sheet';
import { useCallback, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

export function SidePanelCompanion({
    container,
    children,
}: {
    container: HTMLElement;
    children: ReactNode;
}) {
    return createPortal(children, container);
}

export function ResponsiveSidePanel({
    frame,
    title,
    onClose,
    captureFocusReturn,
    canDismiss = () => true,
    suspended = false,
    children,
}: {
    frame: HTMLDivElement | null;
    title: string;
    onClose: () => void;
    captureFocusReturn: () => () => void;
    canDismiss?: (target: EventTarget | null) => boolean;
    suspended?: boolean;
    children: ReactNode;
}) {
    const [host, setHost] = useState<HTMLDivElement>();
    const hostRef = useRef<HTMLDivElement | null>(null);
    const focusedField = useRef<HTMLElement | null>(null);
    const [docked, setDocked] = useState(() => (frame?.clientWidth ?? 0) >= 800);
    const requestedDock = useRef(docked);

    useLayoutEffect(() => {
        if (hostRef.current) return;
        const element = document.createElement('div');
        element.className = 'h-full min-h-0 min-w-0 overflow-hidden';
        element.tabIndex = -1;
        hostRef.current = element;
        setHost(element);
    }, []);

    useLayoutEffect(() => {
        if (!frame) return;
        const measure = () => {
            // A 420px panel needs at least 380px beside it for the grid.
            const next = frame.clientWidth >= 800;
            if (next === requestedDock.current) return;
            requestedDock.current = next;
            const active = document.activeElement;
            // Mark the field before React detaches its wrapper and the browser blurs it.
            focusedField.current = active instanceof HTMLElement && hostRef.current?.contains(active) ? active : null;
            setDocked(next);
        };
        measure();
        const observer = new ResizeObserver(measure);
        observer.observe(frame);
        return () => observer.disconnect();
    }, [frame]);

    // Keep React's portal target fixed while moving it between the dock and the sheet.
    const mountHost = useCallback((container: HTMLDivElement | null) => {
        if (!host || !container) return;
        if (host.parentElement !== container) container.appendChild(host);
        if (!suspended && focusedField.current?.isConnected) {
            focusedField.current.focus({ preventScroll: true });
        } else if (!suspended && docked && !host.contains(document.activeElement)) {
            host.focus({ preventScroll: true });
        }
        focusedField.current = null;
    }, [docked, host, suspended]);

    useLayoutEffect(() => {
        const restoreFocus = captureFocusReturn();
        return () => {
            requestAnimationFrame(() => {
                if (!hostRef.current?.isConnected) restoreFocus();
            });
        };
    }, [captureFocusReturn]);

    return (
        <div
            className="contents"
            onBlurCapture={(event) => {
                if (event.target === focusedField.current && !host?.contains(event.relatedTarget)) {
                    event.stopPropagation();
                }
            }}
            onKeyDown={(event) => {
                if (docked && event.key === 'Escape' && !event.defaultPrevented && host?.contains(event.target as Node) && canDismiss(event.target)) {
                    event.preventDefault();
                    onClose();
                }
            }}
        >
            {suspended ? (
                <div ref={mountHost} hidden inert />
            ) : docked ? (
                <div
                    ref={mountHost}
                    role="region"
                    aria-label={title}
                    data-slot="side-panel-dock"
                    className="h-full min-h-0 w-[420px] shrink-0 overflow-hidden"
                />
            ) : (
                <Sheet open>
                    <SheetContent
                        showCloseButton={false}
                        aria-describedby={undefined}
                        className="h-dvh w-[calc(100dvw-24px)] max-w-[420px] gap-0 border-l-0 sm:max-w-[420px]"
                        onInteractOutside={(event) => event.preventDefault()}
                        onCloseAutoFocus={(event) => event.preventDefault()}
                        onEscapeKeyDown={(event) => {
                            event.preventDefault();
                            if (canDismiss(event.target)) {
                                onClose();
                            }
                        }}
                    >
                        <SheetTitle className="sr-only">{title}</SheetTitle>
                        <div ref={mountHost} className="min-h-0 flex-1" />
                    </SheetContent>
                </Sheet>
            )}
            {host && createPortal(children, host)}
        </div>
    );
}
