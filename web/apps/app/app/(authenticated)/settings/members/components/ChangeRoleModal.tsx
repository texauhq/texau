import { AlertDialog, AlertDialogContent, AlertDialogHeader, AlertDialogTitle } from '@repo/design-system/components/ui/alert-dialog';
import { Label } from '@repo/design-system/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { Button } from '@repo/design-system/components/ui/button';
import { XIcon } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';

interface ChangeRoleModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSubmit: (role: string) => Promise<void>;
  workspaceName: string;
  email: string;
  currentRole: string;
  roleOptions: { value: string; label: string }[];
}

export const ChangeRoleModal = ({
  isOpen,
  onClose,
  onSubmit,
  workspaceName,
  email,
  currentRole,
  roleOptions,
}: ChangeRoleModalProps) => {
  const [role, setRole] = useState(currentRole);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Reset role when modal opens with a different member
  useEffect(() => {
    if (isOpen) {
      setRole(currentRole);
    }
  }, [isOpen, currentRole]);

  const handleSubmit = useCallback(async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSubmitting(true);
    setError(null);
    try {
      await onSubmit(role);
      onClose();
    } catch (err: any) {
      setError(err.message || 'Failed to update role');
    } finally {
      setIsSubmitting(false);
    }
  }, [role, onSubmit, onClose]);

  return (
    <AlertDialog open={isOpen} onOpenChange={(open) => {
      if (!open) onClose();
    }}>
      <AlertDialogContent className="sm:max-w-md">
        <AlertDialogHeader className="flex flex-row items-center justify-between">
          <AlertDialogTitle className="font-semibold text-lg">Change Member Role</AlertDialogTitle>
        </AlertDialogHeader>
        {error && (
          <div className="flex items-center gap-2 rounded-lg border border-destructive/24 bg-destructive/10 p-3">
            <XIcon className="h-4 w-4 shrink-0 text-destructive" />
            <span className="flex-1 text-destructive text-sm">{error}</span>
          </div>
        )}
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label>Workspace</Label>
            <div className="w-full rounded-md border bg-muted px-3 py-2 text-foreground cursor-not-allowed select-none">{workspaceName}</div>
          </div>
          <div className="space-y-2">
            <Label>Email address</Label>
            <div className="w-full rounded-md border bg-muted px-3 py-2 text-foreground cursor-not-allowed select-none">{email}</div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="accessType">Access type</Label>
            <Select value={role} onValueChange={setRole}>
              <SelectTrigger className="w-full">
                <SelectValue placeholder="Select access type" />
              </SelectTrigger>
              <SelectContent>
                {roleOptions.map((r) => (
                  <SelectItem key={r.value} value={r.value}>{r.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="flex gap-2 pt-4">
            <Button type="button" variant="outline" className="flex-1" onClick={onClose} disabled={isSubmitting}>
              Cancel
            </Button>
            <Button type="submit" disabled={isSubmitting} className="flex-1">
              {isSubmitting ? 'Updating...' : 'Update Role'}
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
};
