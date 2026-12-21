import { useSelector } from 'react-redux';
import { useDashboardApi } from '@/services/dashboardApi';
import type { WorkspaceTableItem } from '@/services/types';
import { selectActiveWorkspace } from '@/store/selectors';
import { Badge } from '@repo/design-system/components/ui/badge';
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@repo/design-system/components/ui/card';
import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import { ArrowUpRight, Database, Plus } from 'lucide-react';
import Link from 'next/link';
import { useEffect, useState } from 'react';

/**
 * WorkspaceTable Component
 *
 * A component for displaying a list of workspace tables.
 * This component fetches the list of tables from the API and displays them in a table.
 *
 * @returns JSX element representing the workspace table component
 */

export const WorkspaceTable = () => {
  const { getWorkspaceTables, isAuthReady } = useDashboardApi();
  const activeWorkspace = useSelector(selectActiveWorkspace);
  const workspaceId = activeWorkspace?.id;

  const [tables, setTables] = useState<WorkspaceTableItem[] | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (isAuthReady && workspaceId) {
      const fetchTables = async () => {
        try {
          setIsLoading(true);
          setError(null);
          const response = await getWorkspaceTables();
          setTables(response.data);
        } catch (error) {
          console.error('Error fetching tables:', error);
          setError('Failed to load tables. Please try again.');
          setTables(null);
        } finally {
          setIsLoading(false);
        }
      };
      fetchTables();
    }
  }, [isAuthReady, workspaceId]);

  const getVariant = (isActive: boolean) => {
    return isActive ? 'default' : 'secondary';
  };

  const getLabel = (isActive: boolean): string => {
    return isActive ? 'Active' : 'Inactive';
  };

  return (
    <Card className="overflow-hidden h-full">
      <CardHeader>
        <CardTitle className="font-normal text-foreground text-lg">
          Tables
        </CardTitle>
      </CardHeader>
      <CardContent className="pt-0">
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <div className="text-muted-foreground text-sm">Loading tables...</div>
          </div>
        ) : error ? (
          <div className="flex items-center justify-center py-8">
            <div className="text-destructive text-sm">{error}</div>
          </div>
        ) : tables && tables.length > 0 ? (
          <table className="w-full border-collapse">
            <thead className="border-muted border-b">
              <tr>
                <th className="border-border border-r py-1 pr-4 text-left font-normal text-foreground text-xs">
                  Name
                </th>
                <th className="border-border border-r px-4 py-1 text-left font-normal text-foreground text-xs">
                  Last Updated
                </th>
                <th className="py-1 pl-4 text-left font-normal text-foreground text-xs">
                  Status
                </th>
              </tr>
            </thead>
            <tbody>
              {tables.map((table, index) => (
                <tr
                  key={table.id}
                  className={
                    index < tables.length - 1 ? 'border-muted border-b' : ''
                  }
                >
                  <td className="w-[40%] border-border border-r py-1 pr-4 font-light text-foreground text-xs">
                    <div className="flex items-center justify-between">
                      <div>{table.name}</div>
                      <Link href={`/workbooks/open/${table.id}`}>
                        <Badge
                          variant="secondary"
                          className="cursor-pointer text-foreground "
                        >
                          View <ArrowUpRight />
                        </Badge>
                      </Link>
                    </div>
                  </td>
                  <td className="border-border border-r px-4 py-1 font-light text-foreground text-xs">
                    {new Date(table.updatedAt).toLocaleDateString('en-US', {
                      year: 'numeric',
                      month: 'long',
                      day: 'numeric',
                    })}
                  </td>
                  <td className="py-1 pl-4">
                    <Badge
                      variant={getVariant(table.isActive) as any}
                      className={
                        table.isActive
                          ? 'border-success/24 bg-success/10 text-success'
                          : 'border-border bg-muted text-muted-foreground'
                      }
                    >
                      {getLabel(table.isActive)}
                    </Badge>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <EmptyState
            icon={Database}
            title="No tables yet"
            description="Create your first table to start enriching and managing your data"
          />
        )}
      </CardContent>
    </Card>
  );
};
