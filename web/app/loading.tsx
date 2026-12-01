export default function Loading() {
  return (
    <main className="route-loading" aria-busy="true" aria-label="Po ngarkohet faqja">
      <div className="route-loading-heading">
        <span />
        <span />
      </div>
      <div className="route-loading-grid" aria-hidden="true">
        {Array.from({ length: 6 }, (_, index) => (
          <div className="route-loading-card" key={index}>
            <span className="route-loading-art" />
            <span className="route-loading-line" />
            <span className="route-loading-line route-loading-line-short" />
          </div>
        ))}
      </div>
    </main>
  );
}
