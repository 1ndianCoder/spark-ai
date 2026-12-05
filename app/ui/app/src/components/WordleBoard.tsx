// Ollama Custom: draws a ```wordle block ("AUDIO gybbg" per line) as coloured tiles.
import React from "react";

const colour: Record<string, string> = {
  g: "bg-green-600 border-green-600 text-white",
  y: "bg-yellow-500 border-yellow-500 text-white",
  b: "bg-neutral-500 border-neutral-500 text-white dark:bg-neutral-600 dark:border-neutral-600",
};

const WordleBoard = React.memo(({ text }: { text: string }) => {
  const rows = text
    .split("\n")
    .map((l) => l.trim().match(/^([A-Za-z]{5})\s+([gyb]{5})$/i))
    .filter(Boolean) as RegExpMatchArray[];
  if (!rows.length) return <pre className="my-4 font-mono text-sm">{text}</pre>;
  return (
    <div className="my-5 flex flex-col items-start gap-1.5">
      {rows.map((m, r) => (
        <div key={r} className="flex gap-1.5">
          {m[1].toUpperCase().split("").map((ch, i) => (
            <div
              key={i}
              className={`grid h-12 w-12 place-items-center rounded-md border-2 text-xl font-bold ${colour[m[2][i].toLowerCase()]}`}
            >
              {ch}
            </div>
          ))}
        </div>
      ))}
    </div>
  );
});

export default WordleBoard;
