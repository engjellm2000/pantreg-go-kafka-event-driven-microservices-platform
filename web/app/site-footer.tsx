import Link from "next/link";

export default function SiteFooter() {
  return (
    <footer className="site-footer">
      <Link className="brand" href="/" aria-label="ShopClass, faqja kryesore">
        <span className="brand-mark" aria-hidden="true">S</span>
        <span>ShopClass</span>
      </Link>
      <p>Një treg. Zgjedhja jote.</p>
      <nav aria-label="Lidhjet ndihmëse">
        <Link href="/orders/track">Gjurmë porosinë</Link>
        <Link href="/merchants">Shitësit</Link>
        <Link href="/seller">Bëhu shitës</Link>
        <a href="mailto:support@shopclass.al">Na kontakto</a>
      </nav>
    </footer>
  );
}
