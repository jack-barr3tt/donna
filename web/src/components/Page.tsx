import type { ReactNode } from "react";

export function Page({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-5 pt-6 pb-10">
      <div className="mx-auto min-w-0 max-w-6xl">{children}</div>
    </div>
  );
}
