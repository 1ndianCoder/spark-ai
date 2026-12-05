// Spark AI: the tic-tac-toe board, drawn from a ```tictactoe block (9 characters: X, O or .).
// Empty squares show their number so you know what to type; the winning line glows.
import React from "react";

const LINES = [
  [0, 1, 2], [3, 4, 5], [6, 7, 8],
  [0, 3, 6], [1, 4, 7], [2, 5, 8],
  [0, 4, 8], [2, 4, 6],
];

function Mark({ c }: { c: string }) {
  if (c === "X")
    return (
      <svg viewBox="0 0 40 40" className="h-11 w-11" aria-label="X">
        <path d="M10 10 30 30M30 10 10 30" stroke="#a78bfa" strokeWidth="5" strokeLinecap="round" />
      </svg>
    );
  if (c === "O")
    return (
      <svg viewBox="0 0 40 40" className="h-11 w-11" aria-label="O">
        <circle cx="20" cy="20" r="11" fill="none" stroke="#f472b6" strokeWidth="5" />
      </svg>
    );
  return null;
}

const TicTacToeBoard = React.memo(({ text }: { text: string }) => {
  const b = (text.trim().toUpperCase() + ".........").slice(0, 9).split("");
  const win = LINES.find(([a, c, d]) => b[a] !== "." && b[a] === b[c] && b[c] === b[d]) ?? [];
  return (
    <div className="my-4 inline-grid grid-cols-3 gap-1.5 rounded-2xl bg-white/[0.05] p-2">
      {b.map((c, i) => (
        <div
          key={i}
          className="grid h-16 w-16 place-items-center rounded-xl transition-colors"
          style={{
            background: win.includes(i) ? "rgba(167,139,250,.28)" : "rgba(255,255,255,.06)",
            boxShadow: win.includes(i) ? "0 0 16px rgba(167,139,250,.5)" : undefined,
          }}
        >
          {c === "." ? <span className="text-sm text-neutral-500">{i + 1}</span> : <Mark c={c} />}
        </div>
      ))}
    </div>
  );
});

export default TicTacToeBoard;
