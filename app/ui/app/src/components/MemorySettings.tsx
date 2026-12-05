// Ollama Custom: Settings › Memory. What local models have learned about you, a switch for
// learning, and ways to add, remove or forget everything.
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Field, Label, Description } from "@/components/ui/fieldset";
import { Switch } from "@/components/ui/switch";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { API_BASE } from "@/lib/config";

type Item = { id: string; text: string; source: string; at: string };
type Status = { enabled: boolean; items: Item[]; last_run: string };

const call = async (path: string, init?: RequestInit) => {
  const r = await fetch(`${API_BASE}${path}`, { headers: { "Content-Type": "application/json" }, ...init });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `Request failed (${r.status})`);
  return j;
};

export default function MemorySettings() {
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ["memory"], queryFn: () => call("/api/v1/memory") as Promise<Status> });
  const [text, setText] = useState("");
  const [note, setNote] = useState<string | null>(null);
  const [learning, setLearning] = useState(false);
  const [sure, setSure] = useState(false);
  const refresh = () => qc.invalidateQueries({ queryKey: ["memory"] });
  const items = data?.items ?? [];
  const last = data?.last_run && !data.last_run.startsWith("0001") ? new Date(data.last_run) : null;

  const learnNow = async () => {
    setLearning(true);
    setNote("Reading your recent chats… (this can take a minute)");
    try {
      const r = await call("/api/v1/memory/learn", { method: "POST" });
      setNote(r.added ? `Learned ${r.added} new thing${r.added === 1 ? "" : "s"}` : "Nothing new to learn right now");
      refresh();
    } catch (e) {
      setNote((e as Error).message);
    } finally {
      setLearning(false);
    }
  };

  return (
    <section aria-labelledby="memory-heading" className="space-y-2">
      <h2 id="memory-heading" className="px-1 text-xs font-medium uppercase tracking-wider text-neutral-400 dark:text-neutral-500">
        Memory
      </h2>
      <div className="overflow-hidden rounded-xl bg-white dark:bg-neutral-800">
        <div className="space-y-4 p-4">
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Learn about me</Label>
                <Description>
                  When your Mac has been idle for 5 minutes, a local model reads your recent chats and notes lasting
                  things about you (school, teachers, hobbies, how you like answers), so new chats already know you.
                  Say “remember that…” or “forget that…” in any chat too. Never passwords, phone numbers or addresses.
                  Kept only on this Mac; cloud models never see it.
                  {last && ` Last learned ${last.toLocaleString("en-AU", { weekday: "short", hour: "numeric", minute: "2-digit" })}.`}
                </Description>
              </div>
              <Switch
                checked={data?.enabled ?? true}
                onChange={(v) => void call("/api/v1/memory", { method: "POST", body: JSON.stringify({ enabled: v }) }).then(refresh)}
              />
            </div>
          </Field>

          <Field>
            <Label>What it knows ({items.length})</Label>
            <div className="mt-2 max-h-64 space-y-1.5 overflow-y-auto">
              {items.length === 0 && <p className="text-sm text-neutral-500">Nothing yet.</p>}
              {items.map((it) => (
                <div key={it.id} className="flex items-start justify-between gap-3 rounded-lg bg-neutral-50 px-3 py-2 text-sm dark:bg-neutral-700/50">
                  <span>
                    {it.text}
                    <span className="ml-2 text-xs text-neutral-400">{it.source === "learned" ? "learned" : "you"}</span>
                  </span>
                  <Button
                    plain
                    type="button"
                    className="shrink-0 text-xs"
                    onClick={() => void call(`/api/v1/memory/${encodeURIComponent(it.id)}`, { method: "DELETE" }).then(refresh)}
                  >
                    Forget
                  </Button>
                </div>
              ))}
            </div>
          </Field>

          <div className="flex gap-2">
            <Input
              placeholder="Add something, e.g. I play trumpet in the school band"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && text.trim())
                  void call("/api/v1/memory", { method: "POST", body: JSON.stringify({ text: `The user says: ${text.trim()}` }) }).then(() => {
                    setText("");
                    refresh();
                  });
              }}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" color="white" disabled={learning} onClick={() => void learnNow()}>
              {learning ? "Learning…" : "Learn now"}
            </Button>
            <Button
              type="button"
              color="white"
              onClick={() => {
                if (!sure) {
                  setSure(true);
                  setTimeout(() => setSure(false), 4000);
                  return;
                }
                setSure(false);
                void call("/api/v1/memory/all", { method: "DELETE" }).then(refresh);
              }}
            >
              {sure ? "Click again to forget everything" : "Forget everything"}
            </Button>
            {note && <span className="text-xs text-neutral-500">{note}</span>}
          </div>
        </div>
      </div>
    </section>
  );
}
