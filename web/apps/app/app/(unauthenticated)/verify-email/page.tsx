import { safeReturnUrl } from '@repo/auth/local/sameOriginPath';
import { AuthFrame } from '../components/AuthFrame';
import { VerifyEmailFlow } from '../components/auth/LocalEmailFlows';

type Props = {
  searchParams: Promise<{ token?: string | string[]; next?: string | string[] }>;
};

const first = (v: string | string[] | undefined) => (Array.isArray(v) ? v[0] : v) ?? '';

export default async function VerifyEmailPage({ searchParams }: Props) {
  const params = await searchParams;
  const token = first(params.token);
  return (
    <AuthFrame title={token ? 'Verify your email' : 'Check your email'}>
      <VerifyEmailFlow token={token} next={safeReturnUrl(first(params.next))} />
    </AuthFrame>
  );
}
