import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeRaw from "rehype-raw";
import rehypeSanitize from "rehype-sanitize";
import { sparkSchema } from "@/lib/markdownSchema";

const md = `# Menu

<details>
<summary>Chat with Coco</summary>

Talk to the dog **about** her day.

</details>

- [x] done
- [ ] todo

Press <kbd>Cmd</kbd>+<kbd>C</kbd>, <mark>important</mark>, H<sub>2</sub>O

<script>alert(1)</script><img src=x onerror="alert(2)"><iframe src="https://x.com"></iframe>
`;

describe("Spark AI markdown", () => {
  it("shows dropdowns, keys and checklists, and blocks scripts", () => {
    const out = renderToStaticMarkup(
      <ReactMarkdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeRaw, [rehypeSanitize, sparkSchema]]}>
        {md}
      </ReactMarkdown>,
    );
    for (const k of ["<details", "<summary>Chat with Coco", "<kbd>", "<mark>", "<sub>", "checkbox", "<strong>about</strong>"]) {
      expect(out, k).toContain(k);
    }
    expect(out).not.toContain("<script");
    expect(out).not.toContain("onerror");
    expect(out).not.toContain("<iframe");
  });
});
