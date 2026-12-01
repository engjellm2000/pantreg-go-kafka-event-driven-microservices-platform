import CheckoutForm from "./checkout-form";

export const metadata = { title: "Pagesa" };

export default function CheckoutPage() {
  return (
    <main className="container-page pb-6 pt-4 sm:pt-6">
      <CheckoutForm />
    </main>
  );
}
