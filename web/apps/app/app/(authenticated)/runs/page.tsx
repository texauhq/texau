import { Suspense } from 'react';
import { RunLogList } from './v3/RunLogList';

export default function RunsPage() {
  return (
    <Suspense fallback={null}>
      <RunLogList />
    </Suspense>
  );
}
