// Ollama Custom: Settings › Skills. Lists the SKILL.md skills in ~/.ollama/skills and lets
// you add a pack from a GitHub link, write a quick skill, open the folder or remove one.
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Field, Label, Description } from "@/components/ui/fieldset";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { API_BASE } from "@/lib/config";

type Skill = { id: string; name: string; description: string; files: string[] | null; always: boolean };

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await fetch(`${API_BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...init,
  });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `Request failed (${r.status})`);
  return j as T;
}

export default function SkillsSettings() {
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ["skills"],
    queryFn: () => call<{ skills: Skill[]; dir: string }>("/api/v1/skills"),
  });
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [making, setMaking] = useState(false);
  const [draft, setDraft] = useState({ name: "", description: "", body: "" });
  const refresh = () => qc.invalidateQueries({ queryKey: ["skills"] });

  const install = async () => {
    if (!url.trim()) return;
    setBusy(true);
    setNote(null);
    try {
      const r = await call<{ added: string[] }>("/api/v1/skills/install", {
        method: "POST",
        body: JSON.stringify({ url: url.trim() }),
      });
      setNote(`Added ${r.added.length} skill${r.added.length === 1 ? "" : "s"}: ${r.added.join(", ")}`);
      setUrl("");
      refresh();
    } catch (e) {
      setNote((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const create = async () => {
    if (!draft.name.trim() || !draft.body.trim()) return;
    try {
      await call("/api/v1/skills/create", { method: "POST", body: JSON.stringify(draft) });
      setDraft({ name: "", description: "", body: "" });
      setMaking(false);
      setNote(`Made the skill “${draft.name}”`);
      refresh();
    } catch (e) {
      setNote((e as Error).message);
    }
  };

  const remove = async (s: Skill) => {
    try {
      await call(`/api/v1/skills/${encodeURIComponent(s.id)}`, { method: "DELETE" });
      setNote(`Moved “${s.name}” to the Bin`);
      refresh();
    } catch (e) {
      setNote((e as Error).message);
    }
  };

  const list = data?.skills ?? [];
  return (
    <section aria-labelledby="skills-heading" className="space-y-2">
      <h2
        id="skills-heading"
        className="px-1 text-xs font-medium uppercase tracking-wider text-neutral-400 dark:text-neutral-500"
      >
        Skills
      </h2>
      <div className="overflow-hidden rounded-xl bg-white dark:bg-neutral-800">
        <div className="space-y-4 p-4">
          <Field>
            <Label>Installed skills</Label>
            <Description>
              Skills are SKILL.md instructions (the same format as LM Studio and Claude). One is
              used automatically when your message fits it, or type / in the message box to pick
              one. Tick Always to use a skill in every chat. They're text only: nothing in a
              skill ever runs.
            </Description>
            <div className="mt-3 space-y-2">
              {list.length === 0 && (
                <p className="text-sm text-neutral-500">No skills yet. Add a pack below.</p>
              )}
              {list.map((s) => (
                <div
                  key={s.id}
                  className="flex items-start justify-between gap-3 rounded-lg bg-neutral-50 px-3 py-2 dark:bg-neutral-700/50"
                >
                  <div className="min-w-0">
                    <div className="text-sm font-medium">
                      {s.name} <span className="font-mono text-xs text-neutral-400">/{s.id}</span>
                    </div>
                    <div className="line-clamp-2 text-xs text-neutral-500">{s.description}</div>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    {/* From Uiverse.io by aboalsim114 - https://uiverse.io/aboalsim114/mean-vampirebat-54
                        MIT License, Copyright (c) aboalsim114 (sami abdulhalim) */}
                    <label className="uv-check items-center text-xs text-neutral-500" title="Use this skill in every chat">
                      <input
                        type="checkbox"
                        checked={s.always}
                        onChange={(e) =>
                          void call(`/api/v1/skills/${encodeURIComponent(s.id)}/always`, {
                            method: "POST",
                            body: JSON.stringify({ on: e.target.checked }),
                          }).then(refresh)
                        }
                      />
                      <div className="uv-checkmark"></div>
                      Always
                    </label>
                    <Button plain type="button" className="text-xs" onClick={() => void remove(s)}>
                      Remove
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </Field>

          <Field>
            <Label>Add from GitHub</Label>
            <Description>A public repository link, or one folder of it (…/tree/main/skills/name).</Description>
            <div className="mt-2 flex gap-2">
              <Input
                value={url}
                placeholder="https://github.com/owner/repo"
                onChange={(e) => setUrl(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && void install()}
              />
              <Button type="button" color="white" disabled={busy || !url.trim()} onClick={() => void install()}>
                {busy ? "Adding…" : "Add"}
              </Button>
            </div>
          </Field>

          {making ? (
            <Field>
              <Label>New skill</Label>
              <div className="mt-2 space-y-2">
                <Input placeholder="Name, e.g. maths-tutor" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
                <Input
                  placeholder="When to use it, e.g. explaining maths step by step"
                  value={draft.description}
                  onChange={(e) => setDraft({ ...draft, description: e.target.value })}
                />
                <textarea
                  className="block w-full rounded-lg border border-neutral-200 bg-transparent p-2 text-sm dark:border-neutral-600"
                  rows={6}
                  placeholder="Instructions the AI should follow"
                  value={draft.body}
                  onChange={(e) => setDraft({ ...draft, body: e.target.value })}
                />
                <div className="flex gap-2">
                  <Button type="button" color="white" onClick={() => void create()}>
                    Save skill
                  </Button>
                  <Button plain type="button" onClick={() => setMaking(false)}>
                    Cancel
                  </Button>
                </div>
              </div>
            </Field>
          ) : null}

          <div className="flex flex-wrap items-center gap-2">
            {!making && (
              <Button type="button" color="white" onClick={() => setMaking(true)}>
                Write a skill
              </Button>
            )}
            <Button type="button" color="white" onClick={() => void call("/api/v1/skills/open", { method: "POST" })}>
              Open skills folder
            </Button>
            {note && <span className="text-xs text-neutral-500">{note}</span>}
          </div>
        </div>
      </div>
    </section>
  );
}
