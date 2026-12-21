'use client';

import { Button } from '@repo/design-system/components/ui/button';

interface TestResponse {
  status: number;
  body: unknown;
}

interface HttpColumnTestPanelProps {
  testError: string | null;
  testResponse: TestResponse | null;
  isTesting: boolean;
  onClose: () => void;
}

export const HttpColumnTestPanel = ({
  testError,
  testResponse,
  isTesting,
  onClose,
}: HttpColumnTestPanelProps) => {
  if (!testResponse && !testError && !isTesting) {
    return null;
  }

  return (
    <div className="border-b px-4 py-3 bg-background">
      <div className="flex items-center justify-between gap-3">
        <div className="flex flex-col">
          <div className="text-xs font-semibold text-foreground">Test API Response</div>
          {testError ? (
            <div className="text-xs text-destructive mt-1">{testError}</div>
          ) : testResponse ? (
            <div className="text-xs text-muted-foreground mt-1">
              Status: {testResponse.status}
            </div>
          ) : (
            <div className="text-xs text-muted-foreground mt-1">Waiting for response...</div>
          )}
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onClose}
          disabled={isTesting}
        >
          Close
        </Button>
      </div>

      {testResponse && (
        <pre className="mt-3 rounded-md border bg-muted p-3 text-xs overflow-auto max-h-64 whitespace-pre-wrap break-words">
          {typeof testResponse.body === 'string'
            ? testResponse.body
            : JSON.stringify(testResponse.body, null, 2)}
        </pre>
      )}
    </div>
  );
};
