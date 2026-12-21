import type { LocalUserRecord } from './session';

export type LocalUser = {
  id: string;
  firstName: string | null;
  lastName: string | null;
  fullName: string | null;
  username: null;
  primaryEmailAddress: { id: 'primary'; emailAddress: string };
  emailAddresses: [{ id: 'primary'; emailAddress: string }];
  phoneNumbers: [];
  imageUrl: '';
  hasImage: false;
  twoFactorEnabled: false;
  createdAt: null;
  /** Rejects on the server. The browser provider swaps in a real update. */
  update: (input: { firstName?: string; lastName?: string }) => Promise<void>;
  getSessions: () => Promise<[]>;
};

const FIRST_WHITESPACE = /\s/;

function splitName(name: string): {
  firstName: string | null;
  lastName: string | null;
  fullName: string | null;
} {
  const trimmed = name.trim();
  if (!trimmed) {
    return { firstName: null, lastName: null, fullName: null };
  }
  const space = trimmed.search(FIRST_WHITESPACE);
  if (space === -1) {
    return { firstName: trimmed, lastName: null, fullName: trimmed };
  }
  return {
    firstName: trimmed.slice(0, space),
    lastName: trimmed.slice(space + 1).trim(),
    fullName: trimmed,
  };
}

function rejectNameChange(_input: unknown): Promise<never> {
  return Promise.reject({
    errors: [
      { longMessage: 'Name changes are not available on this server yet.' },
    ],
  });
}

function emptySessions(): Promise<[]> {
  return Promise.resolve([]);
}

export function toLocalUser(record: LocalUserRecord): LocalUser {
  const names = splitName(record.name);
  const email = { id: 'primary' as const, emailAddress: record.email };
  return {
    id: record.id,
    firstName: names.firstName,
    lastName: names.lastName,
    fullName: names.fullName,
    username: null,
    primaryEmailAddress: email,
    emailAddresses: [email],
    phoneNumbers: [],
    imageUrl: '',
    hasImage: false,
    twoFactorEnabled: false,
    createdAt: null,
    update: rejectNameChange,
    getSessions: emptySessions,
  };
}
