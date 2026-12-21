import { Label, Select, TextInput } from "flowbite-react";

export function ModelField({
  id,
  label,
  value,
  models,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  models: string[];
  onChange: (value: string) => void;
}) {
  const options = value && !models.includes(value) ? [value, ...models] : models;
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {options.length > 0 ? (
        <Select id={id} value={value} onChange={(event) => onChange(event.target.value)}>
          {options.map((model) => (
            <option key={model} value={model}>
              {model}
            </option>
          ))}
        </Select>
      ) : (
        <TextInput
          id={id}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          autoComplete="off"
        />
      )}
    </div>
  );
}
