// Removed ModeToggle import
import { isV3, V3_COOKIE, V3_FORCE_COOKIE } from '@/lib/v3';
import imgTable1 from '@repo/design-system/assets/imgTable1.png';
import { cookies } from 'next/headers';
import type { ReactNode } from 'react';

type AuthLayoutProps = {
  readonly children: ReactNode;
};

const AuthLayout = async ({ children }: AuthLayoutProps) => {
  const jar = await cookies();
  const v3 = isV3({
    flag: jar.get(V3_COOKIE)?.value,
    force: jar.get(V3_FORCE_COOKIE)?.value,
  });
  // v3: screens draw their own frame on the plain surface (auth.js frame()).
  if (v3) {
    return <div className="min-h-screen bg-background">{children}</div>;
  }
  return (
    <div className="relative min-h-screen bg-muted flex items-center justify-center p-4">
      {/* Mode Toggle in top right */}
      <div className="absolute top-4 right-4 z-20">
        {/* Removed ModeToggle dropdown */}
      </div>

      {/* Background Image */}
      <div className="absolute inset-0 overflow-hidden">
        <div className="absolute inset-0 flex items-center justify-center">
          <div className="relative w-[1548px] h-[1010px] max-w-none">
            <img
              src={imgTable1.src}
              alt=""
              className="absolute inset-0 w-full h-full object-cover"
            />
            {/* Overlay */}
            <div className="absolute inset-0 bg-gradient-to-r from-muted/80 to-muted/80" />
          </div>
        </div>
      </div>

      {/* Content */}
      <div className="relative z-10 w-full">{children}</div>
    </div>
  );
};

export default AuthLayout;
