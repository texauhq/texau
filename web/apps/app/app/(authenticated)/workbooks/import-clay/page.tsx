'use client';

import { ClayImporterPanel } from '@/components/importer/clay-importer-panel';
import { selectActiveWorkspace } from '@/store/selectors/index';
import { useSelector } from 'react-redux';

export default function ImportClayPage() {
  const activeWorkspace = useSelector(selectActiveWorkspace);
  return <ClayImporterPanel workspaceId={activeWorkspace?.id} />;
}
