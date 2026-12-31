import Markdown from "react-markdown";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";

const remarkPlugins = [remarkGfm, remarkBreaks];

export function AgentMarkdown({ children }: { children: string }) {
  return (
    <div className="agent-markdown min-w-0 wrap-break-word">
      <Markdown
        remarkPlugins={remarkPlugins}
        components={{
          a: ({ href, children: label }) =>
            href ? (
              <a href={href} target="_blank" rel="noreferrer">
                {label}
              </a>
            ) : (
              <span>{label}</span>
            ),
          img: ({ src, alt }) =>
            src ? (
              <a href={src} target="_blank" rel="noreferrer">
                {alt || src}
              </a>
            ) : null,
        }}
      >
        {children}
      </Markdown>
    </div>
  );
}
