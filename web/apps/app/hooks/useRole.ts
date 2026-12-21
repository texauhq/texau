'use client';

import { toast } from '@repo/design-system/components/ui/sonner';
import { useSelector } from 'react-redux';
import { can as roleCan, denyMessage, toRole, type Role } from '@/constants/roles';
import { selectActiveWorkspace } from '@/store/selectors';

/**
 * Courtesy gate for the active workspace role.
 * A missing workspace is member. The backend still enforces the role.
 */
export const useRole = (): {
    role: Role;
    can: (need: Role) => boolean;
    deny: (need: Role) => void;
} => {
    const workspace = useSelector(selectActiveWorkspace);
    const role = toRole(workspace?.role);

    return {
        role,
        can: (need) => roleCan(role, need),
        deny: (need) => {
            toast(denyMessage(role, need));
        },
    };
};
