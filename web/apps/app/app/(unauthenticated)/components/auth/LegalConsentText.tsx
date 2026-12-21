const linkProps = {
  className: 'underline',
  target: '_blank',
  rel: 'noopener noreferrer',
} as const;

/**
 * Label text for the consent checkbox. A document is linked only when its URL
 * is set. With neither URL the text stays, unlinked, so the checkbox Clerk
 * requires keeps a readable label.
 */
export function LegalConsentText({
  termsUrl,
  privacyUrl,
}: {
  termsUrl: string | undefined;
  privacyUrl: string | undefined;
}) {
  const terms = termsUrl ? (
    <a {...linkProps} href={termsUrl}>
      terms of service
    </a>
  ) : null;
  const privacy = privacyUrl ? (
    <a {...linkProps} href={privacyUrl}>
      privacy policy
    </a>
  ) : null;

  if (!terms && !privacy) {
    return <span>I agree to the terms of service and privacy policy.</span>;
  }
  if (terms && privacy) {
    return (
      <span>
        I agree to the {terms} and {privacy}.
      </span>
    );
  }
  return <span>I agree to the {terms ?? privacy}.</span>;
}
