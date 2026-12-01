import CheckoutForm from "./checkout-form";

export const metadata = { title: "Pagesa" };

export default function CheckoutPage() {
  return (
    <main className="checkout-page">
      <section className="checkout-content" aria-labelledby="checkout-title">
        <div className="checkout-intro">
          <h1 id="checkout-title">Përfundo porosinë</h1>
          <p>Çmimi dhe disponueshmëria verifikohen nga shërbimet e ShopClass para regjistrimit të porosisë.</p>
          <p>Porosit si mysafir — llogaria nuk kërkohet.</p>
          <span className="secure-mark"><span aria-hidden="true">✓</span> Pagesë e sigurt</span>
        </div>
        <CheckoutForm />
      </section>
    </main>
  );
}
