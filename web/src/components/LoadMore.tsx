import { Button } from "flowbite-react";
import { useEffect, useRef } from "react";

function scrollParent(node: HTMLElement | null): Element | null {
  let current = node?.parentElement ?? null;
  while (current) {
    const overflowY = getComputedStyle(current).overflowY;
    if (overflowY === "auto" || overflowY === "scroll") {
      return current;
    }
    current = current.parentElement;
  }
  return null;
}

export function LoadMore({
  hasMore,
  loading,
  onLoadMore,
}: {
  hasMore: boolean;
  loading: boolean;
  onLoadMore: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const node = ref.current;
    if (!node || !hasMore) {
      return;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0]?.isIntersecting && !loading) {
          onLoadMore();
        }
      },
      { root: scrollParent(node) },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [hasMore, loading, onLoadMore]);

  if (!hasMore) {
    return null;
  }

  return (
    <div ref={ref} className="py-3">
      <Button color="light" type="button" disabled={loading} onClick={onLoadMore}>
        {loading ? "Loading…" : "Load more"}
      </Button>
    </div>
  );
}
