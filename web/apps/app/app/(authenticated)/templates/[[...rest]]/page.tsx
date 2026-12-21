import { redirect } from 'next/navigation';

// Templates are removed from v3. Old links land on workbooks.
export default function TemplatesPage() {
  redirect('/workbooks');
}
