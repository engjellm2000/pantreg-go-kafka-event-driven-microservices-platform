import Link from "next/link";

export default function NotFound() {
  return (
    <main className="route-error">
      <div>
        <p className="route-error-label">404</p>
        <h1>Faqja nuk u gjet.</h1>
        <p>Lidhja mund të mos jetë më e vlefshme. Kthehu te katalogu ose kërko një produkt.</p>
        <div className="route-error-actions">
          <Link className="button" href="/">Faqja kryesore</Link>
          <Link className="hero-text-link" href="/search">Kërko produkte</Link>
        </div>
      </div>
    </main>
  );
}
