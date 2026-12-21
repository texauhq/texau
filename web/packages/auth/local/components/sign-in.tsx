type SignInProps = {
  forceRedirectUrl?: string;
  signUpForceRedirectUrl?: string;
};

export function SignIn(_props: SignInProps = {}) {
  return <a href="/sign-in">Continue to sign in</a>;
}
