import { Suspense } from 'react';
import { CreateWorkspaceV3 } from './v3/CreateWorkspaceV3';

export default function Page() {
  return (
    <Suspense fallback={<p>Loading...</p>}>
      <CreateWorkspaceV3 />
    </Suspense>
  );
}
