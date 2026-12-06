// Spark AI: the file panel on the right. Read files in their own format, no plugins:
//   PDF (the Mac's own PDF view), pictures, Word/RTF/Pages (as a page), web pages (shown
//   with scripts switched off), Markdown (rendered), CSV (a table), code in 40 languages
//   (highlighted), plain text, and the text of Excel/PowerPoint files.
// Open it with the folder button at the top right, or from a file the AI just made.
import React, { useEffect, useMemo, useState } from "react";
import {
  DocumentTextIcon,
  FolderIcon,
  FolderOpenIcon,
  XMarkIcon,
  ArrowLeftIcon,
  ArrowTopRightOnSquareIcon,
  MagnifyingGlassIcon,
  CodeBracketIcon,
  EyeIcon,
  PhotoIcon,
  TableCellsIcon,
  DocumentIcon,
} from "@heroicons/react/24/outline";
import { API_BASE } from "@/lib/config";
import { highlighter } from "@/lib/highlighter";
import type { BundledLanguage } from "shiki";
// loaded only when a Markdown file is opened
const StreamingMarkdownContent = React.lazy(() => import("./StreamingMarkdownContent"));

type View = {
  name: string;
  path: string;
  ext: string;
  kind: "pdf" | "image" | "html" | "doc" | "markdown" | "csv" | "code" | "text" | "sheet" | "slides";
  size: number;
  modified: string;
  text?: string;
  html?: string;
};
type Entry = { name: string; path: string; dir: boolean; size: number; modified: string };

// ---- open the panel from anywhere ---------------------------------------------------------
type PanelState = { open: boolean; file: string | null };
let state: PanelState = { open: false, file: null };
const subs = new Set<(s: PanelState) => void>();
const set = (s: Partial<PanelState>) => {
  state = { ...state, ...s };
  subs.forEach((f) => f(state));
};
export const openFileInPanel = (path: string) => set({ open: true, file: path });
export const toggleFilePanel = () => set({ open: !state.open });
function usePanel(): PanelState {
  const [s, setS] = useState(state);
  useEffect(() => {
    subs.add(setS);
    return () => {
      subs.delete(setS);
    };
  }, []);
  return s;
}
export const useFilePanelOpen = () => usePanel().open;

// ---- helpers ------------------------------------------------------------------------------
const LANG: Record<string, string> = {
  js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "jsx", ts: "typescript", tsx: "tsx",
  py: "python", rb: "ruby", go: "go", rs: "rust", java: "java", kt: "kotlin", swift: "swift",
  c: "c", h: "c", cpp: "cpp", cc: "cpp", hpp: "cpp", cxx: "cpp", cs: "csharp", php: "php", lua: "lua",
  sh: "bash", bash: "bash", zsh: "bash", json: "json", xml: "xml", yaml: "yaml", yml: "yaml", toml: "toml",
  ini: "ini", cfg: "ini", css: "css", scss: "scss", html: "html", htm: "html", sql: "sql", md: "markdown",
  r: "r", dart: "dart", scala: "scala", pl: "perl", diff: "diff", tex: "latex", graphql: "graphql",
  vue: "vue", svelte: "svelte", svg: "xml",
};

const size = (n: number) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(0)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`);
const when = (iso: string) => {
  const d = new Date(iso);
  return d.toLocaleDateString(undefined, { day: "numeric", month: "short" }) + " " + d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
};
const raw = (p: string) => `${API_BASE}/api/v1/file/raw?path=${encodeURIComponent(p)}`;
const reveal = (path: string, open = false) =>
  fetch(`${API_BASE}/api/v1/file/reveal`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ path, open }) });

function iconFor(name: string, dir: boolean) {
  if (dir) return FolderIcon;
  const e = name.split(".").pop()?.toLowerCase() ?? "";
  if (["png", "jpg", "jpeg", "gif", "webp", "heic", "svg"].includes(e)) return PhotoIcon;
  if (["csv", "tsv", "xlsx", "ods"].includes(e)) return TableCellsIcon;
  if (LANG[e] && !["md", "json"].includes(e)) return CodeBracketIcon;
  if (["pdf", "docx", "doc", "rtf", "pages", "odt"].includes(e)) return DocumentIcon;
  return DocumentTextIcon;
}

// CSV with quotes ("a, b",c)
function parseCSV(text: string, sep: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) {
      if (c === '"' && text[i + 1] === '"') { cell += '"'; i++; }
      else if (c === '"') q = false;
      else cell += c;
    } else if (c === '"') q = true;
    else if (c === sep) { row.push(cell); cell = ""; }
    else if (c === "\n" || c === "\r") {
      if (c === "\r" && text[i + 1] === "\n") i++;
      row.push(cell); rows.push(row); row = []; cell = "";
    } else cell += c;
    if (rows.length > 5000) break;
  }
  if (cell || row.length) { row.push(cell); rows.push(row); }
  return rows;
}

function Code({ text, ext }: { text: string; ext: string }) {
  const lang = LANG[ext] ?? "text";
  const lines = useMemo(() => {
    if (!highlighter || lang === "text") return null;
    try {
      return highlighter.codeToTokensBase(text.slice(0, 400_000), { lang: lang as BundledLanguage, theme: "one-dark" as any });
    } catch {
      return null;
    }
  }, [text, lang]);
  const plain = lines ? null : text.split("\n");
  const count = lines ? lines.length : plain!.length;
  return (
    <div className="flex min-h-full font-mono text-[12.5px] leading-[1.6]">
      <div className="sticky left-0 select-none pr-3 pl-3 text-right text-neutral-500 bg-[#1c1c20] border-r border-white/5">
        {Array.from({ length: count }, (_, i) => (
          <div key={i}>{i + 1}</div>
        ))}
      </div>
      <pre className="m-0 flex-1 overflow-x-auto bg-transparent px-4 text-neutral-200">
        {lines
          ? lines.map((l, i) => (
              <div key={i}>
                {l.length === 0 ? " " : l.map((t, j) => <span key={j} style={{ color: t.color }}>{t.content}</span>)}
              </div>
            ))
          : plain!.map((l, i) => <div key={i}>{l || " "}</div>)}
      </pre>
    </div>
  );
}

// a page with no scripts allowed (web pages and Word documents)
function SafePage({ html, paper }: { html: string; paper?: boolean }) {
  const doc = paper
    ? `<style>body{max-width:720px;margin:28px auto;padding:36px 44px;background:#fff;color:#1f1f1f;font:14px -apple-system,Helvetica,sans-serif;box-shadow:0 2px 20px rgba(0,0,0,.25);border-radius:6px} html{background:#2a2a2e}</style>${html}`
    : html;
  return <iframe title="file" sandbox="" srcDoc={doc} className="h-full w-full border-0 bg-white" />;
}

function Tabs({ tab, setTab, a, b }: { tab: number; setTab: (n: number) => void; a: string; b: string }) {
  return (
    <div className="flex gap-1 rounded-lg bg-white/5 p-0.5 text-xs">
      {[a, b].map((t, i) => (
        <button key={t} onClick={() => setTab(i)} className={`flex items-center gap-1 rounded-md px-2 py-1 ${tab === i ? "bg-white/15 text-white" : "text-neutral-400 hover:text-white"}`}>
          {i === 0 ? <EyeIcon className="h-3.5 w-3.5" /> : <CodeBracketIcon className="h-3.5 w-3.5" />}
          {t}
        </button>
      ))}
    </div>
  );
}

function Viewer({ path }: { path: string }) {
  const [v, setV] = useState<View | null>(null);
  const [err, setErr] = useState("");
  const [tab, setTab] = useState(0);
  useEffect(() => {
    setV(null);
    setErr("");
    setTab(0);
    fetch(`${API_BASE}/api/v1/file/view?path=${encodeURIComponent(path)}`)
      .then((r) => r.json())
      .then((j) => (j.error ? setErr(j.error) : setV(j)))
      .catch(() => setErr("Couldn't open the file"));
  }, [path]);

  if (err) return <p className="p-6 text-sm text-red-400">{err}</p>;
  if (!v) return <p className="p-6 text-sm text-neutral-400">Opening…</p>;

  const hasTabs = v.kind === "markdown" || v.kind === "html";
  let body: React.ReactNode;
  switch (v.kind) {
    case "pdf":
      body = <iframe title={v.name} src={raw(v.path)} className="h-full w-full border-0 bg-neutral-700" />;
      break;
    case "image":
      body = (
        <div className="grid min-h-full place-items-center p-4" style={{ background: "repeating-conic-gradient(#2a2a2e 0 25%, #232327 0 50%) 0 0/20px 20px" }}>
          <img src={raw(v.path)} alt={v.name} className="max-w-full rounded-md shadow-xl" />
        </div>
      );
      break;
    case "doc":
      body = <SafePage html={v.html ?? ""} paper />;
      break;
    case "html":
      body = tab === 0 ? <SafePage html={v.text ?? ""} /> : <Code text={v.text ?? ""} ext="html" />;
      break;
    case "markdown":
      body = tab === 0 ? (
        <div className="px-6 py-5">
          <React.Suspense fallback={<p className="text-sm text-neutral-400">Opening…</p>}>
            <StreamingMarkdownContent content={v.text ?? ""} size="sm" />
          </React.Suspense>
        </div>
      ) : (
        <Code text={v.text ?? ""} ext="md" />
      );
      break;
    case "csv": {
      const rows = parseCSV(v.text ?? "", v.ext === "tsv" ? "\t" : ",");
      body = (
        <table className="min-w-full border-collapse text-[13px]">
          <thead className="sticky top-0 bg-[#26262b]">
            <tr>
              <th className="border-b border-white/10 px-2 py-1.5 text-right text-xs text-neutral-500">#</th>
              {(rows[0] ?? []).map((c, i) => (
                <th key={i} className="border-b border-r border-white/10 px-3 py-1.5 text-left font-semibold text-violet-200">{c}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.slice(1).map((r, i) => (
              <tr key={i} className="odd:bg-white/[0.02] hover:bg-violet-500/10">
                <td className="px-2 py-1 text-right text-xs text-neutral-500">{i + 1}</td>
                {r.map((c, j) => (
                  <td key={j} className="whitespace-nowrap border-r border-white/5 px-3 py-1 text-neutral-200">{c}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      );
      break;
    }
    case "sheet":
    case "slides":
    case "text":
      body = <pre className="m-0 whitespace-pre-wrap px-5 py-4 font-sans text-[13.5px] leading-relaxed text-neutral-200">{v.text}</pre>;
      break;
    default:
      body = <Code text={v.text ?? ""} ext={v.ext} />;
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-2 border-b border-white/10 px-4 py-2.5">
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-semibold text-white">{v.name}</div>
          <div className="text-[11px] text-neutral-400">
            {v.ext.toUpperCase() || "FILE"} · {size(v.size)} · {when(v.modified)}
          </div>
        </div>
        {hasTabs && <Tabs tab={tab} setTab={setTab} a={v.kind === "html" ? "Page" : "Preview"} b="Source" />}
        <button title="Open in its own app" onClick={() => reveal(v.path, true)} className="rounded-md p-1.5 text-neutral-400 hover:bg-white/10 hover:text-white">
          <ArrowTopRightOnSquareIcon className="h-4 w-4" />
        </button>
        <button title="Show in Finder" onClick={() => reveal(v.path)} className="rounded-md p-1.5 text-neutral-400 hover:bg-white/10 hover:text-white">
          <FolderOpenIcon className="h-4 w-4" />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">{body}</div>
    </div>
  );
}

function Browser({ onOpen }: { onOpen: (p: string) => void }) {
  const [dir, setDir] = useState("");
  const [data, setData] = useState<{ dir: string; entries: Entry[]; aiFiles: string; home: string } | null>(null);
  const [find, setFind] = useState("");
  const [err, setErr] = useState("");
  useEffect(() => {
    setErr("");
    fetch(`${API_BASE}/api/v1/files?dir=${encodeURIComponent(dir)}`)
      .then((r) => r.json())
      .then((j) => (j.error ? setErr(j.error) : setData(j)))
      .catch(() => setErr("Couldn't list files"));
  }, [dir]);
  const entries = (data?.entries ?? []).filter((e) => e.name.toLowerCase().includes(find.toLowerCase()));
  const up = data && data.dir !== data.home ? data.dir.split("/").slice(0, -1).join("/") : null;
  const places = data
    ? [
        { name: "AI Files", path: data.aiFiles },
        { name: "Documents", path: `${data.home}/Documents` },
        { name: "Desktop", path: `${data.home}/Desktop` },
        { name: "Downloads", path: `${data.home}/Downloads` },
      ]
    : [];
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap gap-1.5 px-3 pt-3">
        {places.map((p) => (
          <button key={p.name} onClick={() => setDir(p.path)} className={`rounded-full px-2.5 py-1 text-xs ${data?.dir === p.path ? "bg-violet-500/30 text-white" : "bg-white/5 text-neutral-300 hover:bg-white/10"}`}>
            {p.name}
          </button>
        ))}
      </div>
      <div className="flex items-center gap-2 px-3 py-2">
        {up && (
          <button onClick={() => setDir(up)} title="Up a folder" className="rounded-md p-1.5 text-neutral-400 hover:bg-white/10 hover:text-white">
            <ArrowLeftIcon className="h-4 w-4" />
          </button>
        )}
        <div className="flex flex-1 items-center gap-1.5 rounded-lg bg-white/5 px-2.5 py-1.5">
          <MagnifyingGlassIcon className="h-3.5 w-3.5 text-neutral-500" />
          <input value={find} onChange={(e) => setFind(e.target.value)} placeholder="Filter files" className="w-full bg-transparent text-sm text-white outline-none placeholder:text-neutral-500" />
        </div>
      </div>
      <div className="truncate px-4 pb-1 text-[11px] text-neutral-500">{data?.dir.replace(data.home, "~")}</div>
      {err && <p className="px-4 text-sm text-red-400">{err}</p>}
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
        {entries.length === 0 && !err && <p className="px-3 py-6 text-center text-sm text-neutral-500">Nothing here yet. Files the AI makes appear in AI Files.</p>}
        {entries.map((e) => {
          const I = iconFor(e.name, e.dir);
          return (
            <button key={e.path} onClick={() => (e.dir ? setDir(e.path) : onOpen(e.path))} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-left hover:bg-white/[0.07]">
              <I className={`h-4.5 w-4.5 shrink-0 ${e.dir ? "text-violet-300" : "text-neutral-400"}`} />
              <span className="min-w-0 flex-1 truncate text-sm text-neutral-200">{e.name}</span>
              {!e.dir && <span className="shrink-0 text-[11px] text-neutral-500">{size(e.size)}</span>}
            </button>
          );
        })}
      </div>
    </div>
  );
}

export function FilePanel() {
  const { open, file } = usePanel();
  const [width, setWidth] = useState(() => (typeof localStorage !== "undefined" && Number(localStorage.getItem("sparkFilePanelWidth"))) || 480);
  // the top-right buttons move left of the panel
  useEffect(() => {
    document.documentElement.style.setProperty("--spark-panel", `${Math.round(width)}px`);
  }, [width]);
  const drag = (e: React.MouseEvent) => {
    e.preventDefault();
    const start = e.clientX;
    const w0 = width;
    let latest = w0;
    const move = (m: MouseEvent) => {
      latest = Math.min(Math.max(320, w0 + start - m.clientX), window.innerWidth * 0.7);
      setWidth(latest);
    };
    const upFn = () => {
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", upFn);
      if (typeof localStorage !== "undefined") localStorage.setItem("sparkFilePanelWidth", String(Math.round(latest)));
    };
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", upFn);
  };
  return (
    <aside
      className="relative flex h-screen shrink-0 flex-col overflow-hidden border-l border-white/10 bg-[#18181b]/95 transition-[width,opacity] duration-300 ease-out"
      style={{ width: open ? width : 0, opacity: open ? 1 : 0 }}
    >
      {open && (
        <>
          <div onMouseDown={drag} className="absolute left-0 top-0 z-10 h-full w-1.5 cursor-col-resize hover:bg-violet-400/40" />
          <div className="flex h-13 flex-none items-center gap-2 px-3" onMouseDown={() => (window as any).drag?.()}>
            {file && (
              <button onClick={() => set({ file: null })} title="Back to files" className="rounded-md p-1.5 text-neutral-400 hover:bg-white/10 hover:text-white">
                <ArrowLeftIcon className="h-4 w-4" />
              </button>
            )}
            <span className="flex-1 text-sm font-semibold text-white">Files</span>
            <button onClick={() => set({ open: false })} title="Close" className="rounded-md p-1.5 text-neutral-400 hover:bg-white/10 hover:text-white">
              <XMarkIcon className="h-4 w-4" />
            </button>
          </div>
          <div className="min-h-0 flex-1">{file ? <Viewer path={file} /> : <Browser onOpen={(p) => set({ file: p })} />}</div>
        </>
      )}
    </aside>
  );
}
