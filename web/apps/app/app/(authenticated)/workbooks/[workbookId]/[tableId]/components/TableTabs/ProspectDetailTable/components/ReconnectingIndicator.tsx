'use client';

import { useEffect, useState } from 'react';

/** How long live updates may be down before the indicator shows. */
export const RECONNECT_NOTICE_DELAY_MS = 5000;

type LiveUpdatesState = 'disconnected' | 'connecting' | 'connected' | 'error';

/** Tells the user live updates dropped, once they have been down for 5 seconds. */
export function ReconnectingIndicator({ state }: { state: LiveUpdatesState }) {
    const down = state !== 'connected';
    const [visible, setVisible] = useState(false);

    useEffect(() => {
        if (!down) {
            setVisible(false);
            return;
        }
        const timer = setTimeout(() => setVisible(true), RECONNECT_NOTICE_DELAY_MS);
        return () => clearTimeout(timer);
    }, [down]);

    if (!visible) {
        return null;
    }
    return (
        <div
            role="status"
            className="pointer-events-none absolute inset-x-0 top-0 z-10 border-b bg-muted px-4 py-1.5 text-muted-foreground text-xs"
        >
            Reconnecting…
        </div>
    );
}
