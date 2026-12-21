import { PageContainer } from '@/app/(authenticated)/components/v3/PageContainer';
import { Button } from '@repo/design-system/components/ui/button';
import Link from 'next/link';

export function FindLeads() {
  return (
    <PageContainer
      title="Find leads"
      subtitle="Choose Lead Search in Workbooks to search by title, company, or industry and import matching people."
    >
      <div>
        <Button asChild>
          <Link href="/workbooks">Open Workbooks</Link>
        </Button>
      </div>
    </PageContainer>
  );
}
