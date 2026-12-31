import { HRText } from "flowbite-react";

export function DayRule({ label }: { label: string }) {
  return (
    <HRText
      text={label}
      theme={{
        text: "absolute left-1/2 -translate-x-1/2 bg-[#efeae1] px-3 text-sm text-[#5c5348]",
      }}
    />
  );
}
