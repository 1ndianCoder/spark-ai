// Spark AI: the + button. It asks "File or Folder?".
//  - File:   the normal file picker (files are attached to the message)
//  - Folder: the Mac's folder picker, then a permission box: read only, or read and change
//    files. Shared folders show as chips under the message box; × takes one back.
import { useEffect, useRef, useState } from "react";
import { PlusIcon, DocumentIcon, FolderIcon, XMarkIcon, LockClosedIcon, PencilSquareIcon } from "@heroicons/react/24/outline";
import { API_BASE } from "@/lib/config";

type Grant = { path: string; write: boolean };

const short = (p: string) => p.replace(/^\/Users\/[^/]+/, "~");
const name = (p: string) => p.split("/").filter(Boolean).pop() ?? p;

async function api(method: string, body?: unknown, query = ""): Promise<Grant[] | { error: string }> {
  const r = await fetch(`${API_BASE}/api/v1/folders${query}`, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  return r.json();
}

// the shared folders, kept in step across the menu and the chips
let listeners: ((g: Grant[]) => void)[] = [];
function useFolders(): [Grant[], (g: Grant[]) => void] {
  const [gs, setGs] = useState<Grant[]>([]);
  useEffect(() => {
    listeners.push(setGs);
    api("GET").then((r) => Array.isArray(r) && setGs(r)).catch(() => {});
    return () => {
      listeners = listeners.filter((l) => l !== setGs);
    };
  }, []);
  return [gs, (g) => listeners.forEach((l) => l(g))];
}

function pickFolder(): Promise<string | null> {
  return new Promise((resolve) => {
    const w = window as any;
    if (typeof w.selectFolder !== "function") return resolve(null);
    w.__selectFolderCallback = (p: string | null) => {
      delete w.__selectFolderCallback;
      resolve(p);
    };
    w.selectFolder();
  });
}

export function AddMenu({ onFiles }: { onFiles: () => void }) {
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState<string | null>(null); // folder waiting for permission
  const [write, setWrite] = useState(false);
  const [error, setError] = useState("");
  const [, setFolders] = useFolders();
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const chooseFolder = async () => {
    setOpen(false);
    const p = await pickFolder();
    if (p) {
      setWrite(false);
      setError("");
      setAsking(p);
    }
  };

  const share = async () => {
    if (!asking) return;
    const r = await api("POST", { path: asking, write });
    if (!Array.isArray(r)) return setError(r.error);
    setFolders(r);
    setAsking(null);
  };

  const item = "flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm hover:bg-black/5 dark:hover:bg-white/10";
  return (
    <div ref={box} className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex h-9 w-9 items-center justify-center rounded-full bg-white dark:bg-neutral-700 focus:outline-none focus:ring-2 focus:ring-blue-500 cursor-pointer border border-transparent"
        title="Add a file or folder"
      >
        <PlusIcon className="w-4.5 h-4.5 stroke-2 text-neutral-500 dark:text-neutral-400" />
      </button>

      {open && (
        <div className="absolute bottom-11 right-0 z-50 w-56 rounded-xl border border-black/10 bg-white p-1 shadow-xl dark:border-white/10 dark:bg-neutral-800">
          <button
            type="button"
            className={item}
            onClick={() => {
              setOpen(false);
              onFiles();
            }}
          >
            <DocumentIcon className="h-4.5 w-4.5" />
            <div>
              <div className="font-medium">File</div>
              <div className="text-xs text-neutral-500">Attach files to this message</div>
            </div>
          </button>
          <button type="button" className={item} onClick={chooseFolder}>
            <FolderIcon className="h-4.5 w-4.5" />
            <div>
              <div className="font-medium">Folder</div>
              <div className="text-xs text-neutral-500">Let Spark AI use a folder</div>
            </div>
          </button>
        </div>
      )}

      {asking && (
        <div className="fixed inset-0 z-[100] grid place-items-center bg-black/50 p-4" onMouseDown={() => setAsking(null)}>
          <div
            className="w-full max-w-md rounded-2xl border border-white/10 bg-white p-5 text-neutral-900 shadow-2xl dark:bg-neutral-900 dark:text-neutral-100"
            onMouseDown={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-2 text-base font-semibold">
              <FolderIcon className="h-5 w-5 text-violet-400" />
              Share “{name(asking)}” with Spark AI?
            </div>
            <div className="mt-1 truncate text-xs text-neutral-500">{short(asking)}</div>

            <div className="mt-4 space-y-2">
              {[
                { w: false, icon: LockClosedIcon, title: "Read only", desc: "It can look through the folder and read files, but can't change anything." },
                {
                  w: true,
                  icon: PencilSquareIcon,
                  title: "Read and write",
                  desc: "It can also create and change files here when you ask. Anything it replaces is backed up first, and it can never delete.",
                },
              ].map((o) => (
                <button
                  key={o.title}
                  type="button"
                  onClick={() => setWrite(o.w)}
                  className={`flex w-full items-start gap-3 rounded-xl border p-3 text-left transition-colors ${
                    write === o.w ? "border-violet-400 bg-violet-500/10" : "border-black/10 dark:border-white/10 hover:bg-black/5 dark:hover:bg-white/5"
                  }`}
                >
                  <o.icon className="mt-0.5 h-4.5 w-4.5 shrink-0" />
                  <div>
                    <div className="text-sm font-medium">{o.title}</div>
                    <div className="text-xs text-neutral-500 dark:text-neutral-400">{o.desc}</div>
                  </div>
                </button>
              ))}
            </div>
            <p className="mt-3 text-xs text-neutral-500">Only models running on this Mac can use it. Cloud models never see your folders.</p>
            {error && <p className="mt-2 text-xs text-red-500">{error}</p>}
            <div className="mt-4 flex justify-end gap-2">
              <button type="button" onClick={() => setAsking(null)} className="rounded-full px-4 py-2 text-sm hover:bg-black/5 dark:hover:bg-white/10">
                Cancel
              </button>
              <button type="button" onClick={share} className="rounded-full bg-violet-500 px-4 py-2 text-sm font-medium text-white hover:bg-violet-600">
                Share folder
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// the shared folders as chips; × takes a folder back
export function SharedFolders() {
  const [folders, setFolders] = useFolders();
  if (folders.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-1.5 px-4 pt-2">
      {folders.map((f) => (
        <span
          key={f.path}
          title={`${short(f.path)}: ${f.write ? "Spark AI can read and change files here" : "Spark AI can read files here"}`}
          className="inline-flex items-center gap-1.5 rounded-full border border-black/10 bg-black/[0.03] py-1 pl-2.5 pr-1 text-xs dark:border-white/10 dark:bg-white/[0.06]"
        >
          <FolderIcon className="h-3.5 w-3.5 text-violet-400" />
          <span className="max-w-[12rem] truncate">{name(f.path)}</span>
          {f.write ? <PencilSquareIcon className="h-3.5 w-3.5 text-neutral-400" /> : <LockClosedIcon className="h-3.5 w-3.5 text-neutral-400" />}
          <button
            type="button"
            className="grid h-4.5 w-4.5 place-items-center rounded-full hover:bg-black/10 dark:hover:bg-white/15"
            title="Stop sharing this folder"
            onClick={async () => {
              const r = await api("DELETE", undefined, `?path=${encodeURIComponent(f.path)}`);
              if (Array.isArray(r)) setFolders(r);
            }}
          >
            <XMarkIcon className="h-3 w-3" />
          </button>
        </span>
      ))}
    </div>
  );
}
