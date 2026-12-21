type SignUpProps = {
  forceRedirectUrl?: string;
  routing?: 'hash' | 'virtual';
};

export function SignUp(_props: SignUpProps = {}) {
  return <a href="/sign-up">Continue to create an account</a>;
}
