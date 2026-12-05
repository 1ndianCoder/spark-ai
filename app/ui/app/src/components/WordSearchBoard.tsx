/// <reference types="vite/client" />
// Ollama Custom: a playable word search. Hover lights a letter up; press on a letter and
// move to another (across, down, diagonal, or backwards) and the line between lights up;
// click again or let go to choose. Real words stay coloured and get crossed off.
import React, { useMemo, useRef, useState } from "react";
import { API_BASE } from "@/lib/config";

// is this a real word? (the Mac's own dictionary, through Ollama; no internet)
async function isWord(w: string): Promise<boolean> {
  try {
    const r = await fetch(`${API_BASE}/api/v1/isword?w=${encodeURIComponent(w.toLowerCase())}`);
    return !!(await r.json()).word;
  } catch {
    return false;
  }
}


// small icons (no emojis)
const ICON = {
  check: "M20 6 9 17l-5-5",
  star: "M12 2.5l2.9 6.1 6.6.8-4.9 4.6 1.3 6.6L12 17.3l-5.9 3.3 1.3-6.6-4.9-4.6 6.6-.8z",
  trophy: "M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0V4zM17 5h3v2a3 3 0 0 1-3 3M7 5H4v2a3 3 0 0 0 3 3",
};
const Icon = ({ name, fill }: { name: keyof typeof ICON; fill?: string }) => (
  <svg width="14" height="14" viewBox="0 0 24 24" fill={fill ?? "none"} stroke={fill ? "none" : "currentColor"} strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="mr-1 inline-block -translate-y-px" aria-hidden>
    <path d={ICON[name]} />
  </svg>
);

type Cell = [number, number];
const COLOURS = ["#f87171", "#fb923c", "#facc15", "#4ade80", "#22d3ee", "#60a5fa", "#a78bfa", "#f472b6", "#34d399", "#fbbf24", "#818cf8", "#fb7185", "#2dd4bf", "#c084fc", "#a3e635"];

// the cells from a to b, if they're in a straight line (8 directions); otherwise null
function line(a: Cell, b: Cell): Cell[] | null {
  const dr = b[0] - a[0];
  const dc = b[1] - a[1];
  if (dr !== 0 && dc !== 0 && Math.abs(dr) !== Math.abs(dc)) return null;
  const n = Math.max(Math.abs(dr), Math.abs(dc));
  const sr = Math.sign(dr);
  const sc = Math.sign(dc);
  return Array.from({ length: n + 1 }, (_, i) => [a[0] + sr * i, a[1] + sc * i] as Cell);
}

// snap a pointer cell onto the nearest straight line from the start, so it's easy to aim
function snap(a: Cell, b: Cell): Cell {
  const dr = b[0] - a[0];
  const dc = b[1] - a[1];
  if (dr === 0 || dc === 0 || Math.abs(dr) === Math.abs(dc)) return b;
  const ar = Math.abs(dr);
  const ac = Math.abs(dc);
  if (ar > ac * 2) return [b[0], a[1]];
  if (ac > ar * 2) return [a[0], b[1]];
  const n = Math.round((ar + ac) / 2);
  return [a[0] + Math.sign(dr) * n, a[1] + Math.sign(dc) * n];
}

const key = (c: Cell) => `${c[0]},${c[1]}`;

// cell size and gap (px) and the grid's padding, used to place the capsules
const CELL = 32;
const GAP = 2;
const PAD = 8;
const centre = (c: Cell) => ({ x: PAD + c[1] * (CELL + GAP) + CELL / 2, y: PAD + c[0] * (CELL + GAP) + CELL / 2 });

// a rounded capsule ("cylinder") from one cell to another, tilted for diagonals
function Capsule({ a, b, colour, glow }: { a: Cell; b: Cell; colour: string; glow?: boolean }) {
  const p = centre(a);
  const q = centre(b);
  const len = Math.hypot(q.x - p.x, q.y - p.y);
  const angle = (Math.atan2(q.y - p.y, q.x - p.x) * 180) / Math.PI;
  const h = CELL - 2;
  return (
    <div
      className="pointer-events-none absolute rounded-full transition-[width,transform] duration-100"
      style={{
        left: p.x - h / 2,
        top: p.y - h / 2,
        width: len + h,
        height: h,
        transform: `rotate(${angle}deg)`,
        transformOrigin: `${h / 2}px ${h / 2}px`,
        background: colour,
        boxShadow: glow ? `0 0 0 2px rgba(255,255,255,.35), 0 0 14px ${colour}` : "inset 0 1px 0 rgba(255,255,255,.25)",
      }}
    />
  );
}

const WordSearchBoard = React.memo(({ text }: { text: string }) => {
  const { grid, words } = useMemo(() => {
    const [g, w = ""] = text.split(/\n-{3,}\n/);
    return {
      grid: g.split("\n").map((r) => r.trim().toUpperCase()).filter(Boolean),
      words: w.split("\n").map((x) => x.trim().toUpperCase()).filter(Boolean),
    };
  }, [text]);
  const rows = grid.length;
  const cols = rows ? grid[0].length : 0;

  const [start, setStart] = useState<Cell | null>(null);
  const [hover, setHover] = useState<Cell | null>(null);
  const [found, setFound] = useState<{ word: string; cells: Cell[]; colour: string; bonus?: boolean }[]>([]);
  const [flash, setFlash] = useState<React.ReactNode | null>(null);
  const dragged = useRef(false);

  const path = start && hover ? line(start, snap(start, hover))?.filter(([r, c]) => r >= 0 && r < rows && c >= 0 && c < cols) ?? null : null;
  const pathSet = new Set((path ?? []).map(key));
  const foundColour = new Map<string, string>();
  for (const f of found) for (const c of f.cells) foundColour.set(key(c), f.colour);

  const choose = (cells: Cell[] | null) => {
    setStart(null);
    if (!cells || cells.length < 2) return;
    const s = cells.map(([r, c]) => grid[r][c]).join("");
    const rev = s.split("").reverse().join("");
    const word = words.find((w) => (w === s || w === rev) && !found.some((f) => f.word === w));
    const say = (m: React.ReactNode) => {
      setFlash(m);
      setTimeout(() => setFlash(null), 1400);
    };
    if (word) {
      setFound((f) => [...f, { word, cells, colour: COLOURS[f.filter((x) => !x.bonus).length % COLOURS.length] }]);
      say(<><Icon name="check" />{word}!</>);
      return;
    }
    if (found.some((f) => f.word === s || f.word === rev)) return say("Already found that one");
    if (cells.length < 3) return say("Not a word in the list. Try again!");
    // a real word that isn't on the list: a bonus word
    void (async () => {
      const w = (await isWord(s)) ? s : (await isWord(rev)) ? rev : null;
      if (!w) return say("Not a word in the list. Try again!");
      setFound((f) => (f.some((x) => x.word === w) ? f : [...f, { word: w, cells, colour: "#94a3b8", bonus: true }]));
      say(<><Icon name="star" fill="#fbbf24" />Bonus word: {w}!</>);
    })();
  };

  const down = (c: Cell) => {
    dragged.current = false;
    if (start) choose(path); // second click finishes a click-move-click line
    else setStart(c);
  };
  const up = (c: Cell) => {
    if (start && dragged.current && (c[0] !== start[0] || c[1] !== start[1])) choose(path); // let go after dragging
  };

  const main = found.filter((f) => !f.bonus);
  const bonus = found.filter((f) => f.bonus);
  const done = words.length > 0 && main.length === words.length;
  if (!rows) return <pre className="my-4 font-mono text-sm">{text}</pre>;
  return (
    <div className="my-5 flex flex-wrap items-start gap-6 select-none">
      <div
        className="relative inline-grid rounded-xl bg-white shadow-sm dark:bg-neutral-800"
        style={{ gridTemplateColumns: `repeat(${cols}, ${CELL}px)`, gap: GAP, padding: PAD }}
        onMouseLeave={() => setHover(null)}
      >
        {/* capsules sit behind the letters */}
        {found.map((f) => (
          <Capsule key={f.word} a={f.cells[0]} b={f.cells[f.cells.length - 1]} colour={`${f.colour}b3`} />
        ))}
        {path && path.length > 0 && <Capsule a={path[0]} b={path[path.length - 1]} colour="rgba(139,92,246,0.8)" glow />}
        {!start && hover && <Capsule a={hover} b={hover} colour="rgba(139,92,246,0.35)" />}
        {grid.flatMap((row, r) =>
          row.split("").map((ch, c) => {
            const k = key([r, c]);
            const inPath = pathSet.has(k);
            const fc = foundColour.get(k);
            return (
              <div
                key={k}
                onMouseDown={(e) => {
                  e.preventDefault();
                  down([r, c]);
                }}
                onMouseUp={() => up([r, c])}
                onMouseEnter={() => {
                  if (start) dragged.current = true;
                  setHover([r, c]);
                }}
                className="relative z-10 grid cursor-pointer place-items-center font-mono text-[15px] font-semibold"
                style={{
                  width: CELL,
                  height: CELL,
                  color: inPath || fc ? "#fff" : undefined,
                  textShadow: inPath || fc ? "0 1px 2px rgba(0,0,0,.35)" : undefined,
                }}
              >
                {ch}
              </div>
            );
          }),
        )}
      </div>
      <div className="min-w-[9rem]">
        <div className="mb-2 text-sm font-semibold">
          Find these words ({main.length}/{words.length})
        </div>
        <ul className="space-y-1 text-sm">
          {words.map((w) => {
            const f = found.find((x) => x.word === w);
            return (
              <li key={w} className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 rounded-full" style={{ background: f ? f.colour : "rgba(128,128,128,.35)" }} />
                <span className={f ? "text-neutral-400 line-through" : ""}>{w}</span>
              </li>
            );
          })}
        </ul>
      </div>
      <div className="min-w-[8rem]">
        <div className="mb-2 text-sm font-semibold"><Icon name="star" fill="#fbbf24" />Bonus words ({bonus.length})</div>
        {bonus.length === 0 ? (
          <p className="max-w-[10rem] text-xs text-neutral-400">Find a real word that isn't on the list and it goes here.</p>
        ) : (
          <ul className="space-y-1 text-sm">
            {bonus.map((b) => (
              <li key={b.word} className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 rounded-full" style={{ background: b.colour }} />
                {b.word}
              </li>
            ))}
          </ul>
        )}
        <div className="mt-3 min-h-[1.5rem] text-sm font-medium">
          {done ? <><Icon name="trophy" />You found them all!</> : flash ?? (start ? "Now move to the last letter and click" : "Click the first letter of a word")}
        </div>
      </div>
    </div>
  );
});

export default WordSearchBoard;
