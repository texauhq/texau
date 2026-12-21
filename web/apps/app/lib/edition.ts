export type Edition = 'hosted' | 'oss';

// Only the exact string "oss" is the oss edition. Anything else is hosted.
export function edition(): Edition {
  if (process.env.NEXT_PUBLIC_TEXAU_EDITION === 'oss') {
    return 'oss';
  }
  return 'hosted';
}

export function isHosted(): boolean {
  return edition() === 'hosted';
}

// Build-time adapter choice. The backend's auth.provider cannot swap bundles.
export function authProvider(): 'clerk' | 'local' {
  return edition() === 'oss' ? 'local' : 'clerk';
}
