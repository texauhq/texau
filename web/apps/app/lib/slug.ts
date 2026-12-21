export function slugFrom(name: string): string {
  return name
    .toLowerCase()
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+/, '')
    .slice(0, 40)
    .replace(/-+$/, '');
}

/** Same rule as the backend (pkg/wsslug): 3 to 40 characters, words of a-z and 0-9 joined by single dashes. */
export const SLUG_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/;

export function isSlugShape(slug: string): boolean {
  return slug.length >= 3 && slug.length <= 40 && SLUG_PATTERN.test(slug);
}

/** The slug the backend picks from a name: a result under 3 characters gets "-workspace". */
export function autoSlug(name: string): string {
  const slug = slugFrom(name);
  return slug !== '' && slug.length < 3 ? `${slug}-workspace` : slug;
}
