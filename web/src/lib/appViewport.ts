import { useEffect } from "react";

function syncAppViewport(): void {
  const viewport = window.visualViewport;
  const height = viewport?.height ?? window.innerHeight;
  const offsetTop = viewport?.offsetTop ?? 0;
  const root = document.documentElement;
  root.style.setProperty("--app-height", `${height}px`);
  root.style.setProperty("--app-offset-top", `${offsetTop}px`);
  if (window.scrollX !== 0 || window.scrollY !== 0) {
    window.scrollTo(0, 0);
  }
}

export function useAppViewport(): void {
  useEffect(() => {
    const html = document.documentElement;
    const body = document.body;
    html.classList.add("app-shell");
    body.classList.add("app-shell");
    syncAppViewport();
    window.visualViewport?.addEventListener("resize", syncAppViewport);
    window.visualViewport?.addEventListener("scroll", syncAppViewport);
    window.addEventListener("resize", syncAppViewport);
    return () => {
      window.visualViewport?.removeEventListener("resize", syncAppViewport);
      window.visualViewport?.removeEventListener("scroll", syncAppViewport);
      window.removeEventListener("resize", syncAppViewport);
      html.classList.remove("app-shell");
      body.classList.remove("app-shell");
      html.style.removeProperty("--app-height");
      html.style.removeProperty("--app-offset-top");
    };
  }, []);
}
