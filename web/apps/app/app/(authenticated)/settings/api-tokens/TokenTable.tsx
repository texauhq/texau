'use client';

import {
  dateTime,
  displayStatus,
  expiryState,
  longDate,
} from '@/lib/agentTokens';
import type { AgentToken } from '@/services/agentTokensApi';
import { RecordDetails } from '@/app/(authenticated)/components/v3/RecordDetails';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';

type TokenTableProps = {
  label: string;
  tokens: AgentToken[];
  now: Date;
  // Owner name per token, for the workspace list. Omit to hide the column.
  ownerName?: (token: AgentToken) => string;
  // Workspace name per token. Omit to hide the column.
  workspaceName?: (token: AgentToken) => string;
  onRevoke: (token: AgentToken) => void;
};

const STATUS_TEXT = {
  active: 'Active',
  revoked: 'Revoked',
  expired: 'Expired',
} as const;

const STATUS_VARIANT = {
  active: 'success-subtle',
  revoked: 'neutral-subtle',
  expired: 'destructive-subtle',
} as const;

function Expires({ token, now }: { token: AgentToken; now: Date }) {
  const date = longDate(token.expiresAt);
  if (token.status === 'revoked') {
    return <span>{date}</span>;
  }
  const state = expiryState(token, now);
  return (
    <span className="flex flex-col gap-1">
      <span>{date}</span>
      {state === 'soon' ? (
        <Badge variant="warning" className="w-fit">
          Expires soon
        </Badge>
      ) : null}
      {state === 'expired' ? (
        <Badge variant="destructive-subtle" className="w-fit">
          Expired
        </Badge>
      ) : null}
    </span>
  );
}

function LastUsed({ token }: { token: AgentToken }) {
  const at = dateTime(token.lastUsedAt);
  if (!at) {
    return <span className="text-muted-foreground">Never</span>;
  }
  return (
    <span className="flex flex-col">
      <span>{at}</span>
      {token.lastUsedIp ? (
        <span className="text-muted-foreground text-xs">
          from {token.lastUsedIp}
        </span>
      ) : null}
    </span>
  );
}

export function TokenTable({
  label,
  tokens,
  now,
  ownerName,
  workspaceName,
  onRevoke,
}: TokenTableProps) {
  return (
    <Table aria-label={label}>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">Name</TableHead>
          {ownerName ? <TableHead scope="col" className="hidden xl:table-cell">Owner</TableHead> : null}
          {workspaceName ? <TableHead scope="col" className="hidden xl:table-cell">Workspace</TableHead> : null}
          <TableHead scope="col" className="hidden xl:table-cell">Token</TableHead>
          <TableHead scope="col" className="hidden xl:table-cell">Permissions</TableHead>
          <TableHead scope="col" className="hidden xl:table-cell">Created</TableHead>
          <TableHead scope="col" className="hidden xl:table-cell">Expires</TableHead>
          <TableHead scope="col" className="hidden xl:table-cell">Last used</TableHead>
          <TableHead scope="col">Status</TableHead>
          <TableHead scope="col">
            <span className="sr-only">Actions</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {tokens.map((token) => {
          const status = displayStatus(token, now);
          return (
            <TableRow key={token.id} data-testid={`token-row-${token.id}`}>
              <TableCell className="whitespace-normal wrap-anywhere">
                <span className="font-medium">{token.name}</span>
                <RecordDetails className="xl:hidden">
                  {ownerName ? <div>Owner: {ownerName(token)}</div> : null}
                  {workspaceName ? <div>Workspace: {workspaceName(token)}</div> : null}
                  <div className="font-mono">Token: {token.tokenPrefix}...</div>
                  <div>Permissions: {token.scopes.join(', ')}</div>
                  <div>Created: {longDate(token.createdAt)}</div>
                  <div>Expires <Expires token={token} now={now} /></div>
                  <div>Last used: {dateTime(token.lastUsedAt) ?? 'Never'}{token.lastUsedIp ? ` from ${token.lastUsedIp}` : null}</div>
                </RecordDetails>
              </TableCell>
              {ownerName ? <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">{ownerName(token)}</TableCell> : null}
              {workspaceName ? (
                <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">{workspaceName(token)}</TableCell>
              ) : null}
              <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">
                <code className="font-mono text-xs">
                  {token.tokenPrefix}...
                </code>
              </TableCell>
              <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">
                <ul className="flex flex-wrap gap-1">
                  {token.scopes.map((scope) => (
                    <li key={scope}>
                      <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">
                        {scope}
                      </code>
                    </li>
                  ))}
                </ul>
              </TableCell>
              <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">{longDate(token.createdAt)}</TableCell>
              <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">
                <Expires token={token} now={now} />
              </TableCell>
              <TableCell className="hidden whitespace-normal wrap-anywhere xl:table-cell">
                <LastUsed token={token} />
              </TableCell>
              <TableCell className="px-1 align-top xl:px-2 xl:align-middle">
                <Badge variant={STATUS_VARIANT[status]}>
                  {STATUS_TEXT[status]}
                </Badge>
              </TableCell>
              <TableCell className="text-right align-top xl:align-middle">
                {status === 'active' ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => onRevoke(token)}
                    aria-label={`Revoke ${token.name}`}
                  >
                    Revoke
                  </Button>
                ) : null}
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
