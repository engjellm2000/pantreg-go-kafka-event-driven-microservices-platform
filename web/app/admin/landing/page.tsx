import type { Metadata } from "next";
import LandingEditor from "./landing-editor";

export const metadata: Metadata = {
  title: "Redaktimi i faqes kryesore",
  robots: { index: false, follow: false },
};

export default function LandingEditorPage() {
  return <LandingEditor />;
}
