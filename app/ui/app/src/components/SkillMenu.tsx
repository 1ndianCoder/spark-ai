// Ollama Custom: the pop-up that appears when you type "/" in the message box. It lists
// your skills, narrows as you type, and puts "/skill-name " in the box when you pick one.
import { useEffect, useMemo, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { API_BASE } from "@/lib/config";

export type SkillItem = { id: string; name: string; description: string; always: boolean };

export function useSkills() {
  return useQuery({
    queryKey: ["skills"],
    queryFn: async () => {
      const r = await fetch(`${API_BASE}/api/v1/skills`);
      if (!r.ok) return [] as SkillItem[];
      const j = await r.json();
      return (j.skills ?? []) as SkillItem[];
    },
    staleTime: 30_000,
  });
}

// the "/word" being typed at the end of the message, if any
export function slashQuery(text: string): string | null {
  const m = text.match(/(?:^|\s)\/([\w-]*)$/);
  return m ? m[1].toLowerCase() : null;
}

// best matches first: name starts with the query, then contains it, then the description does
export function filterSkills(all: SkillItem[], q: string): SkillItem[] {
  if (!q) return all.slice(0, 50);
  const rank = (s: SkillItem) => {
    const id = s.id.toLowerCase();
    const name = s.name.toLowerCase();
    if (id.startsWith(q) || name.startsWith(q)) return 0;
    if (id.includes(q) || name.includes(q)) return 1;
    if (s.description.toLowerCase().includes(q)) return 2;
    return 9;
  };
  return all
    .map((s) => [rank(s), s] as const)
    .filter(([r]) => r < 9)
    .sort((a, b) => a[0] - b[0] || a[1].id.localeCompare(b[1].id))
    .map(([, s]) => s)
    .slice(0, 50);
}

export default function SkillMenu({
  items,
  active,
  onPick,
  onHover,
}: {
  items: SkillItem[];
  active: number;
  onPick: (s: SkillItem) => void;
  onHover: (i: number) => void;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    listRef.current?.querySelector(`[data-i="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);
  const empty = useMemo(() => items.length === 0, [items]);
  return (
    <div
      ref={listRef}
      role="listbox"
      className="absolute bottom-full left-0 right-0 z-40 mb-2 max-h-72 overflow-y-auto rounded-2xl border border-neutral-200 bg-white p-1.5 shadow-lg dark:border-neutral-700 dark:bg-neutral-900"
    >
      <div className="px-2.5 pb-1 pt-1 text-[11px] font-medium uppercase tracking-wider text-neutral-400">
        Skills
      </div>
      {empty && <div className="px-2.5 py-2 text-sm text-neutral-500">No skill matches that</div>}
      {items.map((s, i) => (
        <button
          type="button"
          key={s.id}
          data-i={i}
          role="option"
          aria-selected={i === active}
          onMouseDown={(e) => {
            e.preventDefault(); // keep focus in the message box
            onPick(s);
          }}
          onMouseEnter={() => onHover(i)}
          className={`flex w-full items-baseline gap-2 rounded-xl px-2.5 py-1.5 text-left ${
            i === active ? "bg-neutral-100 dark:bg-neutral-800" : ""
          }`}
        >
          <span className="shrink-0 font-mono text-sm text-neutral-900 dark:text-neutral-100">/{s.id}</span>
          {s.always && (
            <span className="shrink-0 rounded-full bg-green-500/15 px-1.5 text-[10px] font-medium text-green-600 dark:text-green-400">
              always on
            </span>
          )}
          <span className="truncate text-xs text-neutral-500 dark:text-neutral-400">{s.description}</span>
        </button>
      ))}
    </div>
  );
}
