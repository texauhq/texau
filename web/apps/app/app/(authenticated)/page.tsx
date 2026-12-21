// app/(authenticated)/page.tsx
import { redirect } from 'next/navigation';

export default function AuthenticatedRoot() {
  // redirect('/dashboard'); // Dashboard is temporarily disabled.
  redirect('/workbooks');
}
