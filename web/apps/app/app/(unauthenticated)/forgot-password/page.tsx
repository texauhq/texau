import { AuthFrame } from '../components/AuthFrame';
import { ForgotPasswordFlow } from '../components/auth/LocalEmailFlows';

export default function ForgotPasswordPage() {
  return (
    <AuthFrame title="Reset your password">
      <ForgotPasswordFlow />
    </AuthFrame>
  );
}
