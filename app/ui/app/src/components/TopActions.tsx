// Spark AI: the buttons at the top right of the chat.
//  - Files: opens the file panel
//  - Share: saves this chat as a Markdown file (readable by any AI or notes app) or a PDF,
//    or copies it. Saved files go to Documents/AI Files and open in the file panel.
import { useEffect, useRef, useState } from "react";
import { useParams } from "@tanstack/react-router";
import {
  FolderIcon,
  ArrowUpTrayIcon,
  DocumentTextIcon,
  DocumentIcon,
  ClipboardDocumentIcon,
  CheckIcon,
} from "@heroicons/react/24/outline";
import { API_BASE } from "@/lib/config";
import { getChat } from "@/api";
import { openFileInPanel, toggleFilePanel, useFilePanelOpen } from "./FilePanel";

// the chat as a Markdown document (your messages and Spark AI's answers)
async function chatAsMarkdown(chatId: string): Promise<{ title: string; md: string }> {
  const r = await getChat(chatId);
  const chat: any = (r as any).chat ?? r;
  const title = chat.title || "Spark AI chat";
  const when = new Date().toLocaleString(undefined, { dateStyle: "long", timeStyle: "short" });
  let md = `# ${title}\n\n_Shared from Spark AI · ${when}_\n\n---\n\n`;
  for (const m of chat.messages ?? []) {
    const text = (m.content ?? "").trim();
    if (!text || (m.role !== "user" && m.role !== "assistant")) continue; // skip tool steps
    md += m.role === "user" ? `### You\n\n${text}\n\n` : `### Spark AI${m.model ? ` (${m.model})` : ""}\n\n${text}\n\n`;
  }
  return { title, md };
}

export function TopActions() {
  const params = useParams({ strict: false }) as { chatId?: string };
  const chatId = params.chatId && params.chatId !== "new" ? params.chatId : null;
  const panelOpen = useFilePanelOpen();
  const [menu, setMenu] = useState(false);
  const [busy, setBusy] = useState("");
  const [done, setDone] = useState("");
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!menu) return;
    const close = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setMenu(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [menu]);

  const share = async (format: "md" | "pdf" | "copy") => {
    if (!chatId) return;
    setBusy(format);
    setDone("");
    try {
      const { title, md } = await chatAsMarkdown(chatId);
      if (format === "copy") {
        await navigator.clipboard.writeText(md);
        setDone("Copied");
      } else {
        const name = `${title.replace(/[\\/:*?"<>|]+/g, "-").slice(0, 60)}.${format}`;
        const r = await fetch(`${API_BASE}/api/v1/share`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name, markdown: md }),
        }).then((x) => x.json());
        if (r.error) throw new Error(r.error);
        openFileInPanel(r.path);
        setDone(`Saved to AI Files`);
      }
      setTimeout(() => setMenu(false), 700);
    } catch (e: any) {
      setDone(e?.message ?? "Couldn't share");
    } finally {
      setBusy("");
      setTimeout(() => setDone(""), 2500);
    }
  };

  const btn = "flex h-9 w-9 items-center justify-center rounded-full text-neutral-500 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-neutral-700/75";
  const item = "flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm hover:bg-black/5 dark:hover:bg-white/10 disabled:opacity-50";
  return (
    <div ref={box} className={`absolute top-2 z-30 flex items-center gap-1 transition-[right] duration-300 ${panelOpen ? "right-[calc(var(--spark-panel,480px)+12px)]" : "right-3"}`}>
      {chatId && (
        <div className="relative">
          <button className={btn} title="Share this chat" onClick={() => setMenu((m) => !m)}>
            <ArrowUpTrayIcon className="h-5 w-5" />
          </button>
          {menu && (
            <div className="absolute right-0 top-11 w-64 rounded-xl border border-black/10 bg-white p-1 shadow-xl dark:border-white/10 dark:bg-neutral-800">
              <div className="px-3 pb-1 pt-2 text-xs font-medium text-neutral-500">Share this chat</div>
              <button className={item} disabled={!!busy} onClick={() => share("md")}>
                <DocumentTextIcon className="h-4.5 w-4.5" />
                <div>
                  <div className="font-medium">Markdown file (.md)</div>
                  <div className="text-xs text-neutral-500">Any AI or notes app can read it</div>
                </div>
              </button>
              <button className={item} disabled={!!busy} onClick={() => share("pdf")}>
                <DocumentIcon className="h-4.5 w-4.5" />
                <div>
                  <div className="font-medium">PDF</div>
                  <div className="text-xs text-neutral-500">A neat document to send or print</div>
                </div>
              </button>
              <button className={item} disabled={!!busy} onClick={() => share("copy")}>
                {done === "Copied" ? <CheckIcon className="h-4.5 w-4.5 text-green-500" /> : <ClipboardDocumentIcon className="h-4.5 w-4.5" />}
                <div>
                  <div className="font-medium">Copy</div>
                  <div className="text-xs text-neutral-500">Paste it anywhere</div>
                </div>
              </button>
              {(busy || (done && done !== "Copied")) && (
                <div className="px-3 py-1.5 text-xs text-neutral-500">{busy ? "Making it…" : done}</div>
              )}
            </div>
          )}
        </div>
      )}
      <button className={`${btn} ${panelOpen ? "bg-neutral-100 dark:bg-neutral-700/75" : ""}`} title="Files" onClick={toggleFilePanel}>
        <FolderIcon className="h-5 w-5" />
      </button>
    </div>
  );
}
