import ReactMarkdown from "react-markdown";

// react-markdown does not render raw HTML and sanitises URLs (javascript: is dropped).
// Headings are shifted down one level because the page title is the h1.
export function Markdown({ children }: { children: string }) {
  return (
    <div className="space-y-4 text-mist/85 [&_a]:text-signal [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-edge [&_blockquote]:pl-4 [&_code]:rounded [&_code]:bg-navy [&_code]:px-1 [&_h2]:mt-8 [&_h2]:font-display [&_h2]:text-2xl [&_h2]:font-semibold [&_h2]:text-white [&_h3]:mt-6 [&_h3]:font-display [&_h3]:text-xl [&_h3]:font-semibold [&_h3]:text-white [&_img]:rounded-xl [&_ol]:list-decimal [&_ol]:pl-5 [&_pre]:overflow-x-auto [&_pre]:rounded-xl [&_pre]:bg-navy [&_pre]:p-4 [&_ul]:list-disc [&_ul]:pl-5">
      <ReactMarkdown
        components={{
          h1: ({ children }) => <h2>{children}</h2>,
          h2: ({ children }) => <h2>{children}</h2>,
          h3: ({ children }) => <h3>{children}</h3>,
          a: ({ href, children }) => <a href={href} rel="noopener noreferrer">{children}</a>,
          img: ({ src, alt }) => <img src={typeof src === "string" ? src : undefined} alt={alt ?? ""} loading="lazy" />,
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
