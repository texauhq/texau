ALTER TABLE public."PlanCreditConfig"
    ADD COLUMN "platformPackMaxCredits" integer CHECK ("platformPackMaxCredits" >= 0);
