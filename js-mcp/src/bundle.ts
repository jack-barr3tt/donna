import * as esbuild from "esbuild";
import { allowedPackageNames, packageName } from "./packages.js";

export async function bundleScript(script: string, root: string): Promise<string> {
  const result = await esbuild.build({
    stdin: {
      contents: toModule(script),
      resolveDir: root,
      sourcefile: "script.js",
      loader: "js",
    },
    bundle: true,
    write: false,
    format: "iife",
    globalName: "__donna",
    platform: "neutral",
    target: "es2024",
    logLevel: "silent",
    plugins: [
      {
        name: "allow-script-packages",
        setup(build) {
          build.onResolve({ filter: /.*/ }, (args) => {
            if (args.kind === "entry-point") {
              return undefined;
            }

            if (args.path.startsWith(".") || args.path.startsWith("/")) {
              if (args.importer.endsWith("script.js")) {
                return { errors: [{ text: `import ${args.path} is not allowed` }] };
              }

              return undefined;
            }

            if (args.path.startsWith("node:") || !allowedPackageNames.has(packageName(args.path))) {
              return { errors: [{ text: `package ${packageName(args.path)} is not available` }] };
            }

            return undefined;
          });
        },
      },
    ],
  });

  const file = result.outputFiles[0];
  if (!file) {
    throw new Error("bundle produced no output");
  }

  return file.text;
}

function toModule(script: string): string {
  const { imports, body } = splitImports(script);
  if (/^\s*export\s+default\b/m.test(body) || /^\s*export\s+default\b/m.test(script)) {
    return script;
  }

  return `${imports.join("\n")}\nexport default (async () => {\n${body}\n})();\n`;
}

function splitImports(script: string): { imports: string[]; body: string } {
  const importRe = /\bimport\s+(?:[\s\S]*?\sfrom\s+)?["'][^"']+["']\s*;?/g;
  const imports: string[] = [];
  const body = script.replace(importRe, (statement) => {
    imports.push(statement.trim());
    return "";
  });

  return { imports, body };
}
