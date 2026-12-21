-- Snapshots created before 0034 have planKey = '' because CreateEntitlementSnapshot did not
-- set it. 0034 backfilled only trial, platform, cloud and enterprise. Self-host workspaces kept
-- '', so IsSelfHost() was false and they lost the self-host exemptions (upload size, imports).
-- Fill planKey from the snapshot's source plan, the same value new snapshots get.
UPDATE public."WorkspaceEntitlement" we
SET "planKey"   = p.key,
    "updatedAt" = now()
FROM public."Plan" p
WHERE we."sourcePlanId" = p.id
  AND we."planKey" = '';
