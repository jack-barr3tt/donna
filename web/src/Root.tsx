import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Outlet } from "@tanstack/react-router";
import { ThemeProvider } from "flowbite-react";
import { useState } from "react";
import { ThemeInit } from "../.flowbite-react/init";
import Shell from "./components/shell/Shell";
import { theme } from "./theme";

export function Root() {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { retry: 1, refetchOnWindowFocus: false },
        },
      }),
  );

  return (
    <QueryClientProvider client={queryClient}>
      <ThemeInit />
      <ThemeProvider theme={theme}>
        <Shell>
          <Outlet />
        </Shell>
      </ThemeProvider>
    </QueryClientProvider>
  );
}
