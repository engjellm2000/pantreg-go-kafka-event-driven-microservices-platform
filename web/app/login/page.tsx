import "../auth-styles.css";
import AuthShell from "../auth-shell";
import AuthForm from "./auth-form";

export const metadata = {
  title: "Hyr ose krijo llogari",
  robots: { index: false, follow: false },
};

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ oauth?: string; next?: string | string[]; register?: string }> }) {
  const params = await searchParams;
  return <AuthShell><AuthForm oauthFailed={params.oauth === "failed"} oauthLinkRequired={params.oauth === "link_required"} oauthMfaRequired={params.oauth === "mfa_required"} next={params.next} register={params.register === "1"} /></AuthShell>;
}
