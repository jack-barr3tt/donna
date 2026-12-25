import { Label, Select } from "flowbite-react";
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
    <div className="mt-2 grid max-w-xs gap-1.5">
      <Label htmlFor={id}>Approval</Label>
      <Select
        id={id}
        value={tool.approval}
        disabled={busy}
        onChange={(event) => onChange(event.target.value as "auto" | "manual")}
      >
        <option value="manual">Ask first</option>
        <option value="auto">Run automatically</option>
      </Select>
      <p className="m-0 text-sm text-[#5c5348]">
        {tool.approved_count} approved · {tool.rejected_count} rejected
        {tool.approval_source ? ` · ${tool.approval_source}` : ""}
      </p>
    </div>
  );
}
