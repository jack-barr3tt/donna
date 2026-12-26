import { Checkbox } from "flowbite-react";

type Endpoint = { id: string; method: string; path: string; summary: string };

export function EndpointPicker({
  legend,
  grantable,
  selected,
  onToggle,
  readOnly = false,
}: {
  legend: string;
  grantable: Endpoint[];
  selected: string[];
  onToggle?: (id: string, checked: boolean) => void;
  readOnly?: boolean;
}) {
  const selectedSet = new Set(selected);
  const items = readOnly
    ? grantable.filter((item) => selectedSet.has(item.id))
    : grantable;

  if (readOnly) {
    return (
      <div>
        <p className="mb-1 font-medium">{legend}</p>
        {items.length === 0 ? (
          <p>No operations.</p>
        ) : (
          <ul className="grid gap-2">
            {items.map((item) => (
              <li key={item.id}>
                <strong>
                  {item.method} {item.path}
                </strong>
                {item.summary ? ` — ${item.summary}` : ""}
              </li>
            ))}
          </ul>
        )}
      </div>
    );
  }

  return (
    <fieldset className="grid gap-2">
      <legend className="mb-1">{legend}</legend>
      {items.map((item) => (
        <label key={item.id} className="flex items-start gap-2">
          <Checkbox
            className="mt-1"
            checked={selected.includes(item.id)}
            onChange={(event) => onToggle?.(item.id, event.target.checked)}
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
