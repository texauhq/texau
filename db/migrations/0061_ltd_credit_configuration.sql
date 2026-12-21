ALTER TABLE public."PlanCreditConfig"
    ADD COLUMN "ltdInitialCreditsPerCode" integer CHECK ("ltdInitialCreditsPerCode" >= 0),
    ADD COLUMN "ltdRenewalCreditsPerCode" integer CHECK ("ltdRenewalCreditsPerCode" >= 0);
