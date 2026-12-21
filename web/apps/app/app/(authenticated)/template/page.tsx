import { redirect } from 'next/navigation';

// Templates are removed. The old path lands on workbooks.
export default function TemplatePage() {
  redirect('/workbooks');
}
