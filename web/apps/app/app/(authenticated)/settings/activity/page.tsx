import { showBacklog } from '@/lib/backlog';
import { notFound, redirect } from 'next/navigation';

export default function ActivitySettingsRedirect() {
  if (!showBacklog) notFound();
  redirect('/settings/activities');
}
