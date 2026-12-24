import { defineConfig } from "orval";

export default defineConfig({
  api: {
    input: {
      target: "../api/openapi.yaml",
      parserOptions: {
        externalRefs: {
          allow: ["schemas.yaml"],
        },
      },
    },
    output: {
      mode: "single",
      target: "src/api/generated.ts",
      client: "react-query",
      httpClient: "axios",
      override: {
        mutator: {
          path: "./src/api/mutator.ts",
          name: "customInstance",
        },
      },
    },
  },
});
