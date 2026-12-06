package localtools

// Spark AI: make_file. The model writes the content (Markdown for documents), and Spark AI
// saves it as the type asked for, always as a NEW file in Documents/AI Files:
//   - text types (.md .txt .csv .json .html .py .js .svg …) are saved as written
//   - .docx (Word) and .rtf: Markdown → styled HTML → macOS textutil
//   - .pdf: Markdown → styled HTML → the native helper's A4 PDF maker
// Nothing is ever replaced or deleted.

import (
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var textTypes = map[string]bool{
	".md": true, ".markdown": true, ".txt": true, ".csv": true, ".tsv": true, ".json": true, ".html": true, ".htm": true,
	".css": true, ".js": true, ".ts": true, ".jsx": true, ".tsx": true, ".py": true, ".java": true, ".c": true, ".cpp": true,
	".h": true, ".go": true, ".rs": true, ".swift": true, ".rb": true, ".php": true, ".sh": true, ".xml": true, ".yaml": true,
	".yml": true, ".toml": true, ".ini": true, ".svg": true, ".tex": true, ".ics": true, ".vcf": true, ".sql": true, ".abc": true,
	".lua": true, ".kt": true, ".cs": true, ".log": true,
}

// MakeFileTypes lists what make_file can make (for the model's instructions)
const MakeFileTypes = "md, txt, csv, json, html, svg, code files (py, js, …), docx (Word), rtf and pdf"

// MakeFile saves content as the file type in name's extension and returns where it went.
func MakeFile(ctx context.Context, name, content string) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		ext = ".md"
		name += ext
	}
	switch {
	case textTypes[ext]:
		return Write(name, content)
	case ext == ".docx" || ext == ".rtf" || ext == ".doc" || ext == ".odt":
		if ext == ".doc" {
			ext, name = ".docx", strings.TrimSuffix(name, ".doc")+".docx"
		}
		return convertDoc(ctx, name, content, ext)
	case ext == ".pdf":
		return convertDoc(ctx, name, content, ext)
	}
	return "", fmt.Errorf("can't make %s files yet. I can make %s", ext, MakeFileTypes)
}

// convertDoc: Markdown → HTML → docx/rtf (textutil) or pdf (helper), saved as a new file
func convertDoc(ctx context.Context, name, content, ext string) (string, error) {
	tmp, err := os.MkdirTemp("", "spark-make-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "doc.html")
	page := styledHTML(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)), MarkdownToHTML(content))
	if err := os.WriteFile(src, []byte(page), 0o644); err != nil {
		return "", err
	}
	out := filepath.Join(tmp, "out"+ext)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if ext == ".pdf" {
		cmd = exec.CommandContext(ctx, Helper(), "topdf", src, out)
	} else {
		cmd = exec.CommandContext(ctx, "/usr/bin/textutil", "-convert", strings.TrimPrefix(ext, "."), src, "-output", out)
	}
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("couldn't make the %s: %s", ext, strings.TrimSpace(string(b)))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	return writeBytes(name, data)
}

// writeBytes saves binary content as a NEW file in AI Files (like Write)
func writeBytes(name string, data []byte) (string, error) {
	if err := os.MkdirAll(OutDir(), 0o755); err != nil {
		return "", err
	}
	clean := strings.Trim(badName.ReplaceAllString(filepath.Base(name), "-"), ". ")
	ext := filepath.Ext(clean)
	base := strings.TrimSuffix(clean, ext)
	f := filepath.Join(OutDir(), clean)
	for i := 2; ; i++ {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			break
		}
		f = filepath.Join(OutDir(), fmt.Sprintf("%s %d%s", base, i, ext))
	}
	fh, err := os.OpenFile(f, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	if _, err := fh.Write(data); err != nil {
		return "", err
	}
	return tilde(f), nil
}

func styledHTML(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + html.EscapeString(title) + `</title><style>
body { font-family: -apple-system, "Helvetica Neue", Helvetica, Arial, sans-serif; font-size: 12pt; line-height: 1.45; color: #1f1f1f; }
h1 { font-size: 22pt; color: #4c1d95; margin: 0 0 8pt; }
h2 { font-size: 16pt; color: #5b21b6; margin: 14pt 0 6pt; }
h3 { font-size: 13pt; color: #6d28d9; margin: 12pt 0 4pt; }
code { font-family: Menlo, monospace; font-size: 10.5pt; background: #f3f0ff; }
pre { font-family: Menlo, monospace; font-size: 10pt; background: #f6f6f8; padding: 8pt; }
blockquote { color: #555; border-left: 3pt solid #c4b5fd; padding-left: 8pt; margin-left: 0; }
table { border-collapse: collapse; }
th, td { border: 1px solid #cfcfd6; padding: 4pt 8pt; text-align: left; }
th { background: #ede9fe; }
hr { border: 0; border-top: 1px solid #ddd; }
summary { font-weight: bold; }
</style></head><body>` + body + `</body></html>`
}

// ---- a small Markdown → HTML converter ----------------------------------------------------
// Headings, paragraphs, bold/italic/strike/code/links, lists (with checkboxes), numbered lists,
// tables, code blocks, quotes, rules. Raw <details>/<summary> etc. pass through.

var (
	mdHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	mdUL      = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	mdOL      = regexp.MustCompile(`^(\s*)\d+[.)]\s+(.*)$`)
	mdRule    = regexp.MustCompile(`^\s*(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	mdTableSp = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	mdBold    = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	mdItalic  = regexp.MustCompile(`(^|[^*])\*([^*\s][^*]*?)\*`)
	mdStrike  = regexp.MustCompile(`~~(.+?)~~`)
	mdCode    = regexp.MustCompile("`([^`]+)`")
	mdLink    = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	mdRawTag  = regexp.MustCompile(`(?i)^\s*</?(details|summary|div|br|kbd|mark|sub|sup|u)\b[^>]*>`)
)

func inline(s string) string {
	// keep inline code safe from other formatting
	var codes []string
	s = mdCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+html.EscapeString(mdCode.FindStringSubmatch(m)[1])+"</code>")
		return fmt.Sprintf("\x00%d\x00", len(codes)-1)
	})
	s = escapeKeepTags(s)
	s = mdLink.ReplaceAllString(s, `<a href="$2">$1</a>`)
	s = mdBold.ReplaceAllString(s, "<b>$1$2</b>")
	s = mdItalic.ReplaceAllString(s, "$1<i>$2</i>")
	s = mdStrike.ReplaceAllString(s, "<s>$1</s>")
	for i, c := range codes {
		s = strings.Replace(s, fmt.Sprintf("\x00%d\x00", i), c, 1)
	}
	return s
}

// escape text but keep the few inline HTML tags Markdown allows
var allowedInline = regexp.MustCompile(`(?i)&lt;(/?(?:kbd|mark|sub|sup|u|br|b|i|s)\s*/?)&gt;`)

func escapeKeepTags(s string) string {
	return allowedInline.ReplaceAllString(html.EscapeString(s), "<$1>")
}

func cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(strings.TrimSuffix(row, "|"), "|")
	parts := strings.Split(row, "|")
	for i := range parts {
		parts[i] = inline(strings.TrimSpace(parts[i]))
	}
	return parts
}

// MarkdownToHTML converts the Markdown the model writes into HTML for Word and PDF files.
func MarkdownToHTML(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var b strings.Builder
	var para []string
	list := "" // "ul" or "ol" while in a list
	flush := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}
	endList := func() {
		if list != "" {
			b.WriteString("</" + list + ">\n")
			list = ""
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```"):
			flush()
			endList()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			b.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
		case t == "":
			flush()
			endList()
		case mdRawTag.MatchString(t):
			flush()
			endList()
			b.WriteString(t + "\n")
		case mdHeading.MatchString(t):
			flush()
			endList()
			m := mdHeading.FindStringSubmatch(t)
			n := len(m[1])
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", n, inline(m[2]), n)
		case mdRule.MatchString(t):
			flush()
			endList()
			b.WriteString("<hr>\n")
		case strings.HasPrefix(t, ">"):
			flush()
			endList()
			var q []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				q = append(q, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
			}
			i--
			b.WriteString("<blockquote>" + inline(strings.Join(q, " ")) + "</blockquote>\n")
		case strings.Contains(t, "|") && i+1 < len(lines) && mdTableSp.MatchString(lines[i+1]):
			flush()
			endList()
			b.WriteString("<table>\n<tr>")
			for _, c := range cells(t) {
				b.WriteString("<th>" + c + "</th>")
			}
			b.WriteString("</tr>\n")
			for i += 2; i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != ""; i++ {
				b.WriteString("<tr>")
				for _, c := range cells(lines[i]) {
					b.WriteString("<td>" + c + "</td>")
				}
				b.WriteString("</tr>\n")
			}
			i--
			b.WriteString("</table>\n")
		case mdUL.MatchString(l) || mdOL.MatchString(l):
			flush()
			kind, item := "ul", ""
			if m := mdUL.FindStringSubmatch(l); m != nil {
				item = m[2]
			} else {
				kind, item = "ol", mdOL.FindStringSubmatch(l)[2]
			}
			if list != kind {
				endList()
				b.WriteString("<" + kind + ">\n")
				list = kind
			}
			switch {
			case strings.HasPrefix(item, "[ ] "):
				item = "☐ " + inline(item[4:])
			case strings.HasPrefix(strings.ToLower(item), "[x] "):
				item = "☑ " + inline(item[4:])
			default:
				item = inline(item)
			}
			b.WriteString("<li>" + item + "</li>\n")
		default:
			endList()
			para = append(para, t)
		}
	}
	flush()
	endList()
	return b.String()
}
