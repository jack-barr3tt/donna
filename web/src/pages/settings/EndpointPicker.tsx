import { Checkbox } from "flowbite-react";

export function EndpointPicker({
  legend,
  grantable,
  selected,
  onToggle,
}: {
  legend: string;
  grantable: { id: string; method: string; path: string; summary: string }[];
  selected: string[];
  onToggle: (id: string, checked: boolean) => void;
}) {
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-1">{legend}</legend>
      {grantable.map((item) => (
        <label key={item.id} className="flex items-start gap-2">
          <Checkbox
            className="mt-1"
            checked={selected.includes(item.id)}
            onChange={(event) => onToggle(item.id, event.target.checked)}
          />
          <span>
            <strong>
              {item.method} {item.path}
            </strong>
            {item.summary ? ` — ${item.summary}` : ""}
          </span>
        </label>
      ))}
    </fieldset>
  );
}
