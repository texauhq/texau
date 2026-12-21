export const UPDATE_DISMISSED_KEY = 'texau:update-dismissed';

// Mirrors the backend's GET /admin/update-status.
export type UpdateStatus = {
  current: string;
  latest: string;
  updateAvailable: boolean;
  security: boolean;
  releaseUrl: string;
  checkedAt: string | null;
  enabled: boolean;
};

// Tags carry a "v" (v0.2.3); the copy shows the bare version.
export function bareVersion(version: string): string {
  return version.replace(/^v/, '');
}

// Use the guide from the exact release, even if the default branch has moved on.
export function releaseLinks(url: string) {
  const match = /^(https:\/\/github\.com\/[\w-]+\/[\w-][\w.-]*)\/releases\/tag\/(v\d+\.\d+\.\d+(?:\+[\w.-]+)?)$/.exec(url);
  if (!match) return null;
  return {
    notes: url,
    upgrade: `${match[1]}/blob/${match[2]}/docs/public/self-hosting.md#upgrading`,
  };
}

export function updateMessage(status: UpdateStatus): string {
  const text = `TexAu ${bareVersion(status.latest)} is available. You are on ${bareVersion(status.current)}.`;
  return status.security ? `Security update: ${text}` : text;
}
