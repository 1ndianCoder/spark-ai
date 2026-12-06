import { defaultSchema } from "rehype-sanitize";

// Spark AI: allow a safe set of HTML inside Markdown, so dropdowns (<details>/<summary>),
// keyboard keys (<kbd>), highlights (<mark>), sub/superscript and line breaks show properly.
// Everything else (scripts, styles, iframes, event handlers…) is still stripped.
export const sparkSchema = {
  ...defaultSchema,
  tagNames: [...(defaultSchema.tagNames ?? []), "details", "summary", "kbd", "mark", "sub", "sup", "br", "u", "abbr"],
  attributes: {
    ...defaultSchema.attributes,
    details: ["open"],
    abbr: ["title"],
    code: [...(defaultSchema.attributes?.code ?? []), ["className", /^language-./, "math-inline", "math-display"]],
    span: [...(defaultSchema.attributes?.span ?? []), "className"],
    div: [...(defaultSchema.attributes?.div ?? []), "className"],
  },
};
