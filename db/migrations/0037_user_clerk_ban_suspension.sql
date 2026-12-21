-- A Clerk ban suspends the user (status SUSPENDED). These columns record that the suspension
-- came from the Clerk mirror, which status it replaced, and the time of the last Clerk ban or
-- unban event applied, so lifting the ban restores that status, never reactivates a user
-- suspended for another reason, and an event delivered late cannot undo a newer one.
-- The backend tolerates this migration not being applied yet: the mirror then does nothing.
--
-- The ALTER and the trigger need an ACCESS EXCLUSIVE lock on "User". Behind a long transaction
-- that wait would block every sign-in read queued after it; fail fast instead (as 0010 and
-- 0013 do). The runner applies each file in one transaction, so SET LOCAL ends with it, and
-- re-running the migration is safe. The statements are catalog-only (nullable columns, no
-- default), so they need no long statement time.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

ALTER TABLE public."User"
  ADD COLUMN IF NOT EXISTS "suspendedReason" text,
  ADD COLUMN IF NOT EXISTS "statusBeforeSuspension" public."UserStatus",
  ADD COLUMN IF NOT EXISTS "clerkBanEventAt" timestamptz;

-- Leaving SUSPENDED by any path (the mirror, an operator, a script) clears the recorded reason,
-- so a stale reason cannot later lift a suspension made for another reason.
CREATE OR REPLACE FUNCTION public.user_clear_suspension_reason() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NEW.status IS DISTINCT FROM 'SUSPENDED' THEN
    NEW."suspendedReason" := NULL;
    NEW."statusBeforeSuspension" := NULL;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS user_clear_suspension_reason ON public."User";
CREATE TRIGGER user_clear_suspension_reason
  BEFORE UPDATE ON public."User"
  FOR EACH ROW EXECUTE FUNCTION public.user_clear_suspension_reason();
