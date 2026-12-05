/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "standalone",
  poweredByHeader: false,
  experimental: { cssChunking: "graph" },
  // Product images come from brands' and sellers' own sites at full size
  // (up to 2000x2000). The optimizer resizes them to the sizes the cards and
  // product pages use, as WebP. Any https host is allowed because sellers add
  // their own; local and private IPs are refused (Next.js default), as are
  // SVGs, sources over 5 MB and sizes not listed here.
  images: {
    remotePatterns: [{ protocol: "https", hostname: "**" }],
    // Photos sellers upload, served by app/media (see the catalog service).
    localPatterns: [{ pathname: "/media/products/**", search: "" }, { pathname: "/media/reviews/**", search: "" }],
    formats: ["image/webp"],
    // Few sizes keep each image's srcset (in the HTML of every card) short:
    // cards are at most 280px wide (560px on 2x screens), product photos up
    // to half the screen.
    deviceSizes: [384, 640, 828, 1280],
    imageSizes: [64, 128, 256],
    qualities: [75],
    maximumResponseBody: 5_000_000,
    minimumCacheTTL: 30 * 24 * 60 * 60,
    maximumDiskCacheSize: 256_000_000,
  },
  allowedDevOrigins: ["127.0.0.1", "localhost"],
  async redirects() {
    return [
      // The admin draft preview used to live at /?preview=draft.
      {
        source: "/",
        has: [{ type: "query", key: "preview", value: "draft" }],
        destination: "/preview/landing",
        permanent: false,
      },
    ];
  },
  async rewrites() {
    return {
      // Serve the home page from an on-demand ISR route. "/" itself would be
      // prerendered at build time, when the commerce backend is unreachable.
      beforeFiles: [{ source: "/", destination: "/storefront-home/current" }],
    };
  },
  async headers() {
    return [
      {
        source: "/api/:path*",
        headers: [
          { key: "Cache-Control", value: "private, no-store, max-age=0, must-revalidate" },
          { key: "Pragma", value: "no-cache" },
        ],
      },
      {
        source: "/(.*)",
        headers: [
          {
            key: "Content-Security-Policy",
            value: [
              "default-src 'self'",
              "base-uri 'self'",
              "object-src 'none'",
              "frame-ancestors 'none'",
              "form-action 'self'",
              `script-src 'self' 'unsafe-inline'${process.env.NODE_ENV === "development" ? " 'unsafe-eval'" : ""}`,
              "style-src 'self' 'unsafe-inline'",
              "img-src 'self' data: https:",
              "font-src 'self' data:",
              "connect-src 'self'",
              "upgrade-insecure-requests",
            ].join("; "),
          },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=()" },
          { key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" },
        ],
      },
    ];
  },
};

export default nextConfig;
