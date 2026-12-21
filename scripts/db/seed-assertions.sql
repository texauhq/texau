-- Check the public reference data after a fresh install.
\ir catalog-assertions.sql

DO $$
BEGIN
    IF (SELECT count(*) FROM public."Plan") <> 1
       OR NOT EXISTS (SELECT 1 FROM public."Plan" WHERE key = 'self_host_plan' AND "isCurrent")
       OR EXISTS (SELECT 1 FROM public."CreditAddonPack")
       OR EXISTS (SELECT 1 FROM public."PlanCreditConfig") THEN
        RAISE EXCEPTION 'expected only the self-host plan without credit packs or grants';
    END IF;
END $$;
