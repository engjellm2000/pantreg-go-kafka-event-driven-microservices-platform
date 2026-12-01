import { Skeleton } from "@/components/ui/primitives";

export default function Loading() {
  return (
    <main className="container-page py-6" aria-busy="true" aria-label="Po ngarkohet faqja">
      <Skeleton className="h-8 w-64" />
      <Skeleton className="mt-2 h-4 w-40" />
      <div className="mt-6 grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-3 xl:grid-cols-4" aria-hidden="true">
        {Array.from({ length: 8 }, (_, index) => (
          <div className="rounded-lg border border-line bg-surface p-3" key={index}>
            <Skeleton className="aspect-square w-full" />
            <Skeleton className="mt-3 h-4 w-4/5" />
            <Skeleton className="mt-2 h-5 w-1/3" />
          </div>
        ))}
      </div>
    </main>
  );
}
