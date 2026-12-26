import { Select } from "flowbite-react";
import type { ToolInfo } from "../../api/generated";

export function ToolAccessSelect({
  server,
  tool,
  busy,
  onChange,
}: {
  server: string;
  tool: ToolInfo;
  busy: boolean;
  onChange: (access: "pure" | "impure") => void;
}) {
  const id = `access-${server}-${tool.name}`;

  return (
    <Select
      id={id}
      aria-label={`Access for ${tool.name}`}
      className="w-full sm:w-28 [&_select]:min-w-0 [&_select]:py-1.5"
      value={tool.access}
      disabled={busy}
      onChange={(event) => onChange(event.target.value === "pure" ? "pure" : "impure")}
    >
      <option value="pure">Pure</option>
      <option value="impure">Impure</option>
    </Select>
  );
}
