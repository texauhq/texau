'use client';

import { CommandPalette } from '@/app/(authenticated)/components/v3/CommandPalette';
import { useV3 } from '@/providers/V3Provider';
import { store } from '@/store';
import { Button } from '@repo/design-system/components/ui/button';
import { useAuth } from '@repo/auth/client';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useState } from 'react';
import { Provider } from 'react-redux';

export default function NotFound() {
  const v3 = useV3();
  if (!v3) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-background px-6 text-center">
        <p className="text-muted-foreground text-sm">404</p>
        <h1 className="font-medium text-2xl">This page could not be found.</h1>
        <Button asChild>
          <Link href="/">Go home</Link>
        </Button>
      </div>
    );
  }
  return <MissingPage />;
}

function MissingPage() {
  const pathname = usePathname() ?? '';
  const path = pathname.split('?')[0] ?? '';
  const { isLoaded, isSignedIn } = useAuth();
  const [open, setOpen] = useState(false);
  // Server and the first client render stay signed out. The effect applies Clerk.
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    setSignedIn(Boolean(isLoaded && isSignedIn));
  }, [isLoaded, isSignedIn]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-6">
      <div className="flex max-w-lg flex-col gap-3">
        <p className="text-muted-foreground text-sm">404</p>
        <h1 className="font-medium text-2xl">This page does not exist</h1>
        <p>
          {`The link points to ${path}, and nothing lives there. It was moved, deleted, or the link has a typo.`}
        </p>
        <div className="flex flex-wrap gap-2">
          {signedIn ? (
            <Provider store={store}>
              <div className="flex flex-wrap gap-2">
                <Button asChild>
                  <Link href="/workbooks">Go to workbooks</Link>
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setOpen(true)}
                >
                  Search
                </Button>
              </div>
              <CommandPalette open={open} onOpenChange={setOpen} />
            </Provider>
          ) : (
            <Button asChild>
              <Link href="/sign-in">Go to sign in</Link>
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
