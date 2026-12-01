"use client";

export default function GlobalError({
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  return (
    <html lang="sq">
      <body
        style={{
          margin: 0,
          background: "#f3eddf",
          color: "#37271f",
          fontFamily: '"Segoe UI", Aptos, Arial, sans-serif',
        }}
      >
        <main
          style={{
            minHeight: "100vh",
            display: "grid",
            placeItems: "center",
            padding: "32px 16px",
          }}
        >
          <section
            style={{
              width: "min(560px, 100%)",
              borderTop: "1px solid #d8caba",
              paddingTop: "28px",
            }}
          >
            <p style={{ margin: "0 0 8px", color: "#743941", fontSize: 12, fontWeight: 750 }}>
              Ndodhi një gabim
            </p>
            <h1 style={{ margin: 0, fontSize: "clamp(32px, 7vw, 49px)", letterSpacing: "-0.055em" }}>
              ShopClass nuk u ngarkua.
            </h1>
            <p style={{ lineHeight: 1.6 }}>
              Provo të ngarkosh faqen përsëri.
            </p>
            <button
              type="button"
              onClick={retry}
              style={{
                minHeight: 48,
                border: 0,
                borderRadius: "4px 15px",
                padding: "12px 18px",
                background: "#37271f",
                color: "#fffaf1",
                cursor: "pointer",
                fontWeight: 750,
              }}
            >
              Provo përsëri
            </button>
          </section>
        </main>
      </body>
    </html>
  );
}
