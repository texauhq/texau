'use client';

import { useState, useEffect, useRef } from 'react';
import { InvitationNotification } from './InvitationNotification';
import { useNotificationSSEContext } from './NotificationSSEContext';
import type { NotificationSubscriber } from './NotificationSSEContext';
import { INVITATION_OPEN_EVENT } from './notifications/events';

export function InvitationNotificationWrapper() {
    const [showNotification, setShowNotification] = useState(false);
    // Bumped each time the dialog is re-opened so InvitationNotification remounts
    // and re-fetches pending invites — without this it would only fetch once per
    // page load and stale state would be shown.
    const [openCount, setOpenCount] = useState(0);
    // Tracks whether the current open is a user-initiated re-open (notification
    // click) vs an automatic check on mount or SSE arrival — used to decide
    // whether a "no pending invites" toast should fire.
    const [isManualOpen, setIsManualOpen] = useState(false);

    useEffect(() => {
        setShowNotification(true);
    }, []);

    const { subscribe } = useNotificationSSEContext();

    const subRef = useRef<NotificationSubscriber>({});
    subRef.current.onNotification = (event) => {
        if (event.eventType === 'workspace_member_invited') {
            setIsManualOpen(false);
            setShowNotification(true);
            setOpenCount((c) => c + 1);
        }
    };

    useEffect(() => subscribe(subRef.current), [subscribe]);

    // Listen for the in-drawer click event so users can re-open the dialog from
    // the notification feed after dismissing it.
    useEffect(() => {
        const handler = () => {
            setIsManualOpen(true);
            setShowNotification(true);
            setOpenCount((c) => c + 1);
        };
        window.addEventListener(INVITATION_OPEN_EVENT, handler);
        return () => window.removeEventListener(INVITATION_OPEN_EVENT, handler);
    }, []);

    if (!showNotification) {
        return null;
    }

    return (
        <InvitationNotification
            key={openCount}
            onClose={() => setShowNotification(false)}
            isManualOpen={isManualOpen}
        />
    );
}
