import { Checkbox, Label, Select } from "flowbite-react";
import { leakSuggestion, type ToolDraft, type ToolTrust } from "../../lib/tools";

export function ToolClassifyList({
  tools,
  trust,
  onChange,
}: {
  tools: ToolDraft[];
  trust: ToolTrust;
  onChange: (tools: ToolDraft[]) => void;
}) {
  function update(name: string, patch: Partial<ToolDraft>) {
    onChange(tools.map((tool) => (tool.name === name ? { ...tool, ...patch } : tool)));
  }

  if (tools.length === 0) {
    return <p>No tools have been discovered yet.</p>;
  }

  return (
    <ul className="m-0 grid list-none gap-3 p-0">
      {tools.map((tool) => {
        const suggestion = leakSuggestion(trust, tool.inputSchema);
        return (
          <li key={tool.name} className="border border-[#d9d0c1] p-3">
            <label className="flex items-start gap-2">
              <Checkbox
                className="mt-1"
                checked={tool.enabled}
                onChange={(event) => update(tool.name, { enabled: event.target.checked })}
              />
              <span>
                <strong>{tool.name}</strong>
                {tool.newlyDiscovered ? " · newly discovered, disabled until classified" : ""}
                {tool.description ? ` — ${tool.description}` : ""}
              </span>
            </label>
            {suggestion ? <p className="mt-2 mb-0">{suggestion}</p> : null}
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              <div className="grid gap-1.5">
                <Label htmlFor={`access-${tool.name}`}>Access</Label>
                <Select
                  id={`access-${tool.name}`}
                  value={tool.access}
                  onChange={(event) =>
                    update(tool.name, {
                      access: event.target.value === "pure" ? "pure" : "impure",
                    })
                  }
                >
                  <option value="pure">Pure</option>
                  <option value="impure">Impure</option>
                </Select>
              </div>
              {tool.access === "impure" ? (
                <div className="grid gap-1.5">
                  <Label htmlFor={`approval-${tool.name}`}>Default approval</Label>
                  <Select
                    id={`approval-${tool.name}`}
                    value={tool.approval}
                    onChange={(event) =>
                      update(tool.name, {
                        approval: event.target.value === "auto" ? "auto" : "manual",
                      })
                    }
                  >
                    <option value="manual">Manual</option>
                    <option value="auto">Auto</option>
                  </Select>
                </div>
              ) : null}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
