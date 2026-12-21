import { Button } from '@repo/design-system/components/ui/button';
import { ArrowRight, Copy, Loader2, RotateCcw, Zap } from 'lucide-react';

interface HttpColumnFormFooterProps {
  isEditMode: boolean;
  isSaving: boolean;
  isTesting: boolean;
  urlTrimmed: string;
  onReset: () => void;
  onCopyCurl?: () => void;
  onTestApi: () => void;
  onSubmit: () => void;
}

export function HttpColumnFormFooter({
  isEditMode,
  isSaving,
  isTesting,
  urlTrimmed,
  onReset,
  onCopyCurl,
  onTestApi,
  onSubmit,
}: HttpColumnFormFooterProps) {
  return (
    <div className="flex items-center justify-end border-t px-4 py-3">
      <div className="flex items-center gap-2">
        <Button type="button" variant="outline" size="sm" onClick={onReset}>
          <RotateCcw className="h-3 w-3" />
          <span>Reset</span>
        </Button>
        {onCopyCurl ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={onCopyCurl}
            disabled={!urlTrimmed}
          >
            <Copy className="mr-1.5 h-3.5 w-3.5" />
            Copy cURL
          </Button>
        ) : null}
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onTestApi}
          disabled={isTesting || !urlTrimmed}
        >
          {isTesting ? (
            <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
          ) : (
            <Zap className="mr-1.5 h-3.5 w-3.5" />
          )}
          Test API
        </Button>
        <Button type="button" size="sm" onClick={onSubmit} disabled={isSaving}>
          {isSaving && <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />}
          {isEditMode ? 'Update HTTP column' : 'Create HTTP column'}
          {!isSaving && <ArrowRight className="ml-1.5 h-3.5 w-3.5" />}
        </Button>
      </div>
    </div>
  );
}
