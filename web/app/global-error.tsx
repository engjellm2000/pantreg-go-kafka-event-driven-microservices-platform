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
          background: "#f6f7f9",
          color: "#0f172a",
          fontFamily: '"Inter Variable", "Segoe UI", system-ui, sans-serif',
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
              width: "min(520px, 100%)",
              background: "#ffffff",
              border: "1px solid #e2e8f0",
              borderRadius: 16,
              padding: "32px",
              textAlign: "center",
            }}
          >
            <p style={{ margin: "0 0 8px", color: "#b42323", fontSize: 13, fontWeight: 600 }}>
              Ndodhi një gabim
            </p>
            <h1 style={{ margin: 0, fontSize: 24, letterSpacing: "-0.02em" }}>
              ShopClass nuk u ngarkua.
            </h1>
            <p style={{ lineHeight: 1.6, color: "#64748b" }}>
              Provo të ngarkosh faqen përsëri.
            </p>
            <button
              type="button"
              onClick={retry}
              style={{
                minHeight: 44,
                border: 0,
                borderRadius: 8,
                padding: "10px 20px",
                background: "#124c86",
                color: "#ffffff",
                cursor: "pointer",
                fontWeight: 600,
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
