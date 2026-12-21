import { SignUp as ClerkSignUp } from "@clerk/nextjs";

interface SignUpProps {
  forceRedirectUrl?: string;
  routing?: "hash" | "virtual";
}

export const SignUp = ({ forceRedirectUrl = "/workbooks", routing }: SignUpProps = {}) => (
  <ClerkSignUp
    forceRedirectUrl={forceRedirectUrl}
    routing={routing}
    appearance={{
      elements: {
        header: "hidden",
      },
    }}
  />
);