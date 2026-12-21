import { useEffect, useState } from 'react';

export const PASSWORD_HELP = 'At least 8 characters.';

export function useAuthFields() {
  const [issue, setIssue] = useState<{
    field: HTMLElement;
    message: string;
  } | null>(null);

  useEffect(() => {
    issue?.field.focus();
  }, [issue]);

  function validate(form: HTMLFormElement) {
    for (const field of form.querySelectorAll<HTMLInputElement>(
      'input[required]'
    )) {
      const isPassword = field.autocomplete.endsWith('password');
      const value = isPassword ? field.value : field.value.trim();
      let message: string | undefined;
      if (!value) {
        const label = field.labels?.[0]?.textContent?.toLowerCase() || 'value';
        message = `Enter your ${label}.`;
      } else if (field.validity.typeMismatch) {
        message = 'Enter a valid email address.';
      } else if (field.minLength > 0 && value.length < field.minLength) {
        message = `Use at least ${field.minLength} characters for the password.`;
      }
      if (message) {
        setIssue({ field, message });
        return false;
      }
    }
    setIssue(null);
    return true;
  }

  return {
    validate,
    setIssue,
    error(id: string) {
      return issue?.field.id === id ? issue.message : undefined;
    },
    attributes(id: string, helpId?: string) {
      const invalid = issue?.field.id === id;
      return {
        'aria-invalid': invalid || undefined,
        'aria-describedby': invalid ? `${id}-error` : helpId,
        onInput: () => {
          if (invalid) setIssue(null);
        },
      };
    },
  };
}

export type AuthFields = ReturnType<typeof useAuthFields>;
