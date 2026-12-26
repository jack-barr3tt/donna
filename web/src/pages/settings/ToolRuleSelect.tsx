import { Select } from "flowbite-react";
import type { ToolInfo } from "../../api/generated";

export function ToolRuleSelect({
  server,
  tool,
  busy,
  onChange,
}: {
  server: string;
  tool: ToolInfo;
  busy: boolean;
  onChange: (mode: "auto" | "manual") => void;
}) {
  if (tool.access !== "impure" || !tool.approval) {
    return null;
  }

  const id = `rule-${server}-${tool.name}`;

  return (
    <Select
      id={id}
      aria-label={`Approval for ${tool.name}`}
      className="w-full sm:w-28 [&_select]:min-w-0 [&_select]:py-1.5"
      value={tool.approval}
      disabled={busy}
      onChange={(event) => onChange(event.target.value as "auto" | "manual")}
    >
      <option value="manual">Manual</option>
      <option value="auto">Auto</option>
    </Select>
  );
}
