import { AuthFrame } from '../components/AuthFrame';
import { ResetPasswordFlow } from '../components/auth/LocalEmailFlows';

type Props = { searchParams: Promise<{ token?: string | string[] }> };

export default async function ResetPasswordPage({ searchParams }: Props) {
  const { token } = await searchParams;
  return (
    <AuthFrame title="Set a new password">
      <ResetPasswordFlow
        token={(Array.isArray(token) ? token[0] : token) ?? ''}
      />
    </AuthFrame>
  );
}
