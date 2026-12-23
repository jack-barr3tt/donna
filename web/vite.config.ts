import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import flowbiteReact from "flowbite-react/plugin/vite";

const apiProxy = {
  target: "http://127.0.0.1:8080",
  changeOrigin: true,
};

export default defineConfig({
  plugins: [react(), tailwindcss(), flowbiteReact()],
  server: {
    host: "127.0.0.1",
    proxy: {
      "/health": apiProxy,
      "/auth": apiProxy,
      "/captures": apiProxy,
      "/plans": apiProxy,
      "/sync": apiProxy,
      "/attachments": apiProxy,
      "/devices": apiProxy,
      "/inference": apiProxy,
      "/tools": apiProxy,
      "/memories": apiProxy,
      "/robots": apiProxy,
      "/robot": apiProxy,
      "/river": apiProxy,
    },
  },
});
