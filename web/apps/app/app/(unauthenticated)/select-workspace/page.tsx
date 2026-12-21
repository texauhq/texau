import { Suspense } from 'react';
import { SelectWorkspaceV3 } from './v3/SelectWorkspaceV3';

export default function Page() {
  return (
    <Suspense fallback={<p>Loading...</p>}>
      <SelectWorkspaceV3 />
    </Suspense>
  );
}
