import type { Thing, WithContext } from 'schema-dts';

type JsonLdProps = {
  code: WithContext<Thing>;
};

/** Escape </ to prevent breaking out of script tag (XSS defense in depth). */
function safeJsonLdStringify(code: WithContext<Thing>): string {
  return JSON.stringify(code).replace(/<\//g, '<\\/');
}

export const JsonLd = ({ code }: JsonLdProps) => (
  <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: safeJsonLdStringify(code) }} />
);

export * from 'schema-dts';
