import { Page } from "./Page";

type PlaceholderProps = {
  title: string;
  children: string;
};

export function Placeholder({ title, children }: PlaceholderProps) {
  return (
    <Page>
      <main className="max-w-xl">
        <h1 className="mb-2 text-[1.6rem]">{title}</h1>
        <p>{children}</p>
      </main>
    </Page>
  );
}
