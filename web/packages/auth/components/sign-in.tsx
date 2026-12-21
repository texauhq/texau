import { SignIn as ClerkSignIn } from "@clerk/nextjs";

interface SignInProps {
    forceRedirectUrl?: string;
    signUpForceRedirectUrl?: string;
}

export const SignIn = ({
    forceRedirectUrl = "/workbooks",
    signUpForceRedirectUrl = forceRedirectUrl,
}: SignInProps = {}) => (
    <ClerkSignIn
        forceRedirectUrl={forceRedirectUrl}
        signUpForceRedirectUrl={signUpForceRedirectUrl}
        appearance={{
            elements: {
                header: "hidden",
            },
        }}
    />
);