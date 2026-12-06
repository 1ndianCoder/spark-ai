// Spark AI: "Spark AI wants to…" cards. Anything that changes something (a command, an app
// install, a GitHub push, a dev server, an Outlook draft) waits here for Allow or Deny.
import { useEffect, useState } from "react";
import { CommandLineIcon, ServerStackIcon, EnvelopeIcon, ShieldCheckIcon } from "@heroicons/react/24/outline";
import { API_BASE } from "@/lib/config";

type Approval = { id: string; kind: string; title: string; detail: string; folder?: string; created: string };

const icon = (k: string) => (k === "server" ? ServerStackIcon : k === "app" ? EnvelopeIcon : CommandLineIcon);

export function ApprovalCards() {
  const [items, setItems] = useState<Approval[]>([]);
  useEffect(() => {
    let alive = true;
    const poll = async () => {
      try {
        const r = await fetch(`${API_BASE}/api/v1/approvals`);
        const j = await r.json();
        if (alive) setItems(Array.isArray(j) ? j : []);
      } catch {
        /* server starting */
      }
    };
    poll();
    const t = setInterval(poll, 1000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  const answer = async (id: string, allow: boolean) => {
    setItems((xs) => xs.filter((x) => x.id !== id));
    await fetch(`${API_BASE}/api/v1/approvals/${id}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ allow }),
    }).catch(() => {});
  };

  if (items.length === 0) return null;
  return (
    <div className="pointer-events-none fixed bottom-6 right-6 z-[90] flex w-[380px] flex-col gap-3">
      {items.map((a) => {
        const I = icon(a.kind);
        const risky = /PUBLIC|Delete|push|Post/i.test(a.title);
        return (
          <div
            key={a.id}
            className="spark-spinner pointer-events-auto rounded-2xl border border-violet-400/30 bg-white/95 p-4 shadow-2xl backdrop-blur dark:bg-neutral-900/95"
          >
            <div className="flex items-start gap-3">
              <span className={`grid h-9 w-9 shrink-0 place-items-center rounded-xl ${risky ? "bg-amber-500/20 text-amber-400" : "bg-violet-500/20 text-violet-300"}`}>
                <I className="h-5 w-5" />
              </span>
              <div className="min-w-0 flex-1">
                <div className="text-xs font-medium text-neutral-500">Spark AI wants to</div>
                <div className="text-sm font-semibold text-neutral-900 dark:text-white">{a.title}</div>
              </div>
            </div>
            <pre className="mt-3 max-h-40 overflow-auto whitespace-pre-wrap rounded-lg bg-neutral-100 p-2.5 font-mono text-[12px] text-neutral-800 dark:bg-black/40 dark:text-neutral-200">
              {a.detail}
            </pre>
            {a.folder && <div className="mt-1.5 truncate text-[11px] text-neutral-500">in {a.folder}</div>}
            <div className="mt-3 flex items-center gap-2">
              <ShieldCheckIcon className="h-4 w-4 text-neutral-400" />
              <span className="flex-1 text-[11px] text-neutral-500">Only allow it if you expected this.</span>
              <button onClick={() => answer(a.id, false)} className="rounded-full px-3.5 py-1.5 text-sm hover:bg-black/5 dark:text-neutral-200 dark:hover:bg-white/10">
                Deny
              </button>
              <button onClick={() => answer(a.id, true)} className="rounded-full bg-violet-500 px-3.5 py-1.5 text-sm font-medium text-white hover:bg-violet-600">
                Allow
              </button>
            </div>
          </div>
        );
      })}
    </div>
  );
}
