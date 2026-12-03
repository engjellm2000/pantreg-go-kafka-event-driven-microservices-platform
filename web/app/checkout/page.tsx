import CheckoutForm from "./checkout-form";
import styles from "./page.module.css";

export const metadata = { title: "Pagesa" };

export default function CheckoutPage() {
  return (
    <main className={`${styles.page} container-page`}>
      <CheckoutForm />
    </main>
  );
}
