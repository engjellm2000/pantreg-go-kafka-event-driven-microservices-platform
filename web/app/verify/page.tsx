import VerifyForm from "./verify-form";

export const metadata = {
  title: "Verifiko emailin",
  robots: { index: false, follow: false },
};

export default async function VerifyPage({ searchParams }: { searchParams: Promise<{ next?: string | string[] }> }) {
  const params = await searchParams;
  const next = typeof params.next === "string" && params.next.startsWith("/") && !params.next.startsWith("//")
    ? params.next
    : undefined;
  return <main className="auth-page"><VerifyForm next={next} /></main>;
}
