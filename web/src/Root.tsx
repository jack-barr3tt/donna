import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "flowbite-react";
import { useState } from "react";
import { ThemeInit } from "../.flowbite-react/init";
import { AuthGate } from "./components/AuthGate";
import { AuthProvider } from "./components/AuthProvider";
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
        <AuthProvider>
          <AuthGate />
        </AuthProvider>
      </ThemeProvider>
    </QueryClientProvider>
  );
}
