-- Remember which Stripe payment paid for a credit top-up, so a refund or dispute of that
-- payment can take the credits back.
ALTER TABLE public."CreditLedger" ADD COLUMN IF NOT EXISTS "stripePaymentIntentId" text;
CREATE INDEX IF NOT EXISTS "CreditLedger_stripePaymentIntentId_idx"
    ON public."CreditLedger" ("stripePaymentIntentId")
    WHERE "stripePaymentIntentId" IS NOT NULL;
