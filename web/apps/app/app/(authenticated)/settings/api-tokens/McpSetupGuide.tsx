'use client';

import { env } from '@/env';
import { docsUrl } from '@/lib/publicUrls';
import { Button } from '@repo/design-system/components/ui/button';
import { Check, ChevronDown, ChevronRight, Copy } from 'lucide-react';
import { useId, useState } from 'react';

export const INSECURE_REMOTE_HTTP_WARNING =
  'texau-mcp refuses to send a token over plain http to a remote server. Put the API behind https first.';

const LOOPBACK_HOSTS = new Set(['localhost', '127.0.0.1', '::1', '[::1]']);

type ConfigTab = 'claude' | 'json';
type CopyTarget = 'login' | 'login-windows' | 'claude' | 'json';
type CopyStatus = { target: CopyTarget; ok: boolean } | null;

const COPY_ANNOUNCEMENT: Record<CopyTarget, string> = {
  login: 'Login command copied to the clipboard.',
  'login-windows':
    'Windows (PowerShell) login command copied to the clipboard.',
  claude: 'Claude Code command copied to the clipboard.',
  json: 'JSON config copied to the clipboard.',
};

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Nothing is logged.
  }
  return false;
}

export function mcpApiUrl(): string {
  const configured = env.NEXT_PUBLIC_API_URL?.trim();
  return configured || '<API URL>';
}

export function isRemotePlainHttp(apiUrl: string): boolean {
  try {
    const parsed = new URL(apiUrl);
    if (parsed.protocol !== 'http:') {
      return false;
    }
    return !LOOPBACK_HOSTS.has(parsed.hostname.toLowerCase());
  } catch {
    return false;
  }
}

export function mcpLoginCommand(apiUrl: string): string {
  return `TEXAU_API_URL=${apiUrl} texau-mcp login --token`;
}

export function mcpWindowsLoginCommand(apiUrl: string): string {
  return `$env:TEXAU_API_URL="${apiUrl}"; texau-mcp login --token`;
}

export function mcpClaudeAddCommand(apiUrl: string): string {
  return `claude mcp add texau -e TEXAU_API_URL=${apiUrl} -- texau-mcp serve`;
}

export function mcpConfigJson(apiUrl: string): string {
  return JSON.stringify(
    {
      mcpServers: {
        texau: {
          command: 'texau-mcp',
          args: ['serve'],
          env: {
            TEXAU_API_URL: apiUrl,
          },
        },
      },
    },
    null,
    2
  );
}

type CodeBlockProps = {
  code: string;
  copyLabel: string;
  copied: boolean;
  onCopy: () => void;
};

function CodeBlock({ code, copyLabel, copied, onCopy }: CodeBlockProps) {
  return (
    <div className="flex items-start gap-2">
      <pre
        // biome-ignore lint/a11y/noNoninteractiveTabindex: scrollable code regions must be keyboard reachable
        tabIndex={0}
        className="w-full min-w-0 overflow-x-auto rounded-md border border-input bg-muted px-3 py-2 font-mono text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <code>{code}</code>
      </pre>
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="shrink-0"
        aria-label={copyLabel}
        onClick={onCopy}
      >
        {copied ? (
          <Check aria-hidden="true" className="size-3.5" />
        ) : (
          <Copy aria-hidden="true" className="size-3.5" />
        )}
        Copy
      </Button>
    </div>
  );
}

type McpSetupGuideProps = {
  title: string;
  defaultOpen?: boolean;
};

export function McpSetupGuide({
  title,
  defaultOpen = false,
}: McpSetupGuideProps) {
  const ids = useId();
  const [open, setOpen] = useState(defaultOpen);
  const [tab, setTab] = useState<ConfigTab>('claude');
  const [copyStatus, setCopyStatus] = useState<CopyStatus>(null);

  const apiUrl = mcpApiUrl();
  const insecureRemoteHttp = isRemotePlainHttp(apiUrl);
  const loginCommand = mcpLoginCommand(apiUrl);
  const windowsLoginCommand = mcpWindowsLoginCommand(apiUrl);
  const claudeAddCommand = mcpClaudeAddCommand(apiUrl);
  const jsonConfig = mcpConfigJson(apiUrl);
  const docs = docsUrl();

  async function onCopy(target: CopyTarget, text: string) {
    const ok = await writeClipboard(text);
    setCopyStatus({ target, ok });
  }

  const panelId = `${ids}-panel`;
  const claudeTabId = `${ids}-tab-claude`;
  const jsonTabId = `${ids}-tab-json`;
  const claudePanelId = `${ids}-tabpanel-claude`;
  const jsonPanelId = `${ids}-tabpanel-json`;

  return (
    <div className="rounded-lg border border-border">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((current) => !current)}
        className="flex w-full items-center gap-2 px-4 py-3 text-left font-medium text-sm hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {open ? (
          <ChevronDown aria-hidden="true" className="size-4 shrink-0" />
        ) : (
          <ChevronRight aria-hidden="true" className="size-4 shrink-0" />
        )}
        <span>{title}</span>
      </button>

      {open ? (
        <div
          id={panelId}
          className="flex flex-col gap-3 border-border border-t px-4 py-3 text-sm"
        >
          {insecureRemoteHttp ? (
            <p role="alert" className="text-destructive text-xs">
              {INSECURE_REMOTE_HTTP_WARNING}
            </p>
          ) : (
            <>
              <ol className="flex flex-col gap-4">
                <li className="flex flex-col gap-1.5">
                  <p className="font-medium text-xs">1. Sign in</p>
                  <CodeBlock
                    code={loginCommand}
                    copyLabel="Copy login command"
                    copied={copyStatus?.target === 'login' && copyStatus.ok}
                    onCopy={() => onCopy('login', loginCommand)}
                  />
                  <div className="flex flex-col gap-1">
                    <p className="text-muted-foreground text-xs">
                      Windows (PowerShell)
                    </p>
                    <CodeBlock
                      code={windowsLoginCommand}
                      copyLabel="Copy Windows (PowerShell) login command"
                      copied={
                        copyStatus?.target === 'login-windows' && copyStatus.ok
                      }
                      onCopy={() =>
                        onCopy('login-windows', windowsLoginCommand)
                      }
                    />
                  </div>
                  <p className="text-muted-foreground text-xs">
                    Paste the token when asked, then press Enter.
                  </p>
                </li>

                <li className="flex flex-col gap-2">
                  <p className="font-medium text-xs">
                    2. Add the server to your assistant
                  </p>
                  <div
                    role="tablist"
                    aria-label="Assistant configuration format"
                    className="flex gap-1"
                  >
                    <Button
                      type="button"
                      id={claudeTabId}
                      role="tab"
                      size="sm"
                      variant={tab === 'claude' ? 'secondary' : 'ghost'}
                      aria-selected={tab === 'claude'}
                      aria-controls={claudePanelId}
                      onClick={() => setTab('claude')}
                    >
                      Claude Code
                    </Button>
                    <Button
                      type="button"
                      id={jsonTabId}
                      role="tab"
                      size="sm"
                      variant={tab === 'json' ? 'secondary' : 'ghost'}
                      aria-selected={tab === 'json'}
                      aria-controls={jsonPanelId}
                      onClick={() => setTab('json')}
                    >
                      JSON config
                    </Button>
                  </div>

                  {tab === 'claude' ? (
                    <div
                      id={claudePanelId}
                      role="tabpanel"
                      aria-labelledby={claudeTabId}
                    >
                      <CodeBlock
                        code={claudeAddCommand}
                        copyLabel="Copy Claude Code command"
                        copied={
                          copyStatus?.target === 'claude' && copyStatus.ok
                        }
                        onCopy={() => onCopy('claude', claudeAddCommand)}
                      />
                    </div>
                  ) : (
                    <div
                      id={jsonPanelId}
                      role="tabpanel"
                      aria-labelledby={jsonTabId}
                    >
                      <CodeBlock
                        code={jsonConfig}
                        copyLabel="Copy JSON config"
                        copied={copyStatus?.target === 'json' && copyStatus.ok}
                        onCopy={() => onCopy('json', jsonConfig)}
                      />
                    </div>
                  )}

                  <p className="text-muted-foreground text-xs">
                    Use the same address in both steps. texau-mcp remembers the
                    address you signed in to and refuses a different one.
                  </p>
                </li>

                <li className="flex flex-col gap-1">
                  <p className="font-medium text-xs">3. Check the connection</p>
                  <p className="text-muted-foreground text-xs">
                    Ask the assistant: &apos;Use the whoami tool.&apos;
                  </p>
                  <p className="text-muted-foreground text-xs">
                    Write tools stay off until{' '}
                    <code className="rounded bg-muted px-1 py-0.5 font-mono text-foreground text-xs">
                      TEXAU_MCP_ENABLE_WRITES=true
                    </code>{' '}
                    is set.
                    {docs ? (
                      <>
                        {' '}
                        <a
                          href={docs}
                          target="_blank"
                          rel="noreferrer"
                          className="text-foreground underline"
                        >
                          Full guide
                        </a>
                      </>
                    ) : null}
                  </p>
                </li>
              </ol>

              <output
                aria-live="polite"
                className="block min-h-4 text-muted-foreground text-xs"
              >
                {copyStatus
                  ? copyStatus.ok
                    ? COPY_ANNOUNCEMENT[copyStatus.target]
                    : 'Could not copy. Select the text and copy it by hand.'
                  : null}
              </output>
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}
