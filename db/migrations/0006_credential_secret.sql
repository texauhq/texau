-- Encrypted credential store used when CREDENTIAL_STORE=db.
-- "value" is AES-256-GCM ciphertext. New writes use prefix cs2: (name-bound AAD).
-- cs1: values still open. Never store plaintext.
CREATE TABLE IF NOT EXISTS public."CredentialSecret" (
  "secretName" text NOT NULL,
  "keyName"    text NOT NULL,
  "value"      text NOT NULL,
  "createdAt"  timestamptz NOT NULL DEFAULT now(),
  "updatedAt"  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY ("secretName", "keyName")
);
