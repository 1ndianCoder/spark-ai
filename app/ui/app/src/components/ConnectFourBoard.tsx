// Spark AI: the Connect Four board, drawn from a ```connect4 block (6 lines of 7: R, Y or .).
// Column numbers sit on top so you know what to type; a winning four glows.
import React from "react";

function winning(g: string[][]): Set<string> {
  const dirs = [[0, 1], [1, 0], [1, 1], [1, -1]];
  for (let r = 0; r < 6; r++)
    for (let c = 0; c < 7; c++) {
      const p = g[r]?.[c];
      if (!p || p === ".") continue;
      for (const [dr, dc] of dirs) {
        const cells = [0, 1, 2, 3].map((k) => [r + dr * k, c + dc * k]);
        if (cells.every(([rr, cc]) => g[rr]?.[cc] === p)) return new Set(cells.map(([rr, cc]) => `${rr},${cc}`));
      }
    }
  return new Set();
}

const ConnectFourBoard = React.memo(({ text }: { text: string }) => {
  const rows = text
    .split("\n")
    .map((l) => l.trim().toUpperCase())
    .filter(Boolean)
    .slice(0, 6)
    .map((l) => (l + ".......").slice(0, 7).split(""));
  while (rows.length < 6) rows.unshift(".......".split(""));
  const win = winning(rows);
  return (
    <div className="my-4 inline-block">
      <div className="mb-1 grid grid-cols-7 gap-1.5 px-2 text-center text-xs text-neutral-400">
        {[1, 2, 3, 4, 5, 6, 7].map((n) => (
          <span key={n}>{n}</span>
        ))}
      </div>
      <div className="grid grid-cols-7 gap-1.5 rounded-2xl p-2" style={{ background: "linear-gradient(180deg,#3b2a7a,#2a1f5c)" }}>
        {rows.flatMap((row, r) =>
          row.map((p, c) => {
            const lit = win.has(`${r},${c}`);
            const fill = p === "R" ? "radial-gradient(circle at 35% 35%,#fb7185,#e11d48)" : p === "Y" ? "radial-gradient(circle at 35% 35%,#fde68a,#f59e0b)" : "rgba(0,0,0,.45)";
            return (
              <div
                key={`${r},${c}`}
                className="h-9 w-9 rounded-full transition-shadow"
                style={{
                  background: fill,
                  boxShadow: lit ? "0 0 0 3px #fff, 0 0 14px rgba(255,255,255,.7)" : p === "." ? "inset 0 2px 4px rgba(0,0,0,.6)" : "inset 0 -2px 3px rgba(0,0,0,.25)",
                }}
              />
            );
          }),
        )}
      </div>
    </div>
  );
});

export default ConnectFourBoard;
