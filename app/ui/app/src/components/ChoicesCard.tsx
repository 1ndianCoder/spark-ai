// Spark AI: when Spark isn't sure what you mean, it asks with a ```choices block. Each line is
// one answer; picking one sends it as your reply.
// From Uiverse.io by nazar-gavrylyk - https://uiverse.io/nazar-gavrylyk/fast-turtle-85
// MIT License, Copyright (c) nazar-gavrylyk (Nazar)
import React from "react";

export function ChoicesCard({ text }: { text: string }) {
  const options = text
    .split("\n")
    .map((l) => l.replace(/^\s*(?:[-*]|\d+[.)])\s*/, "").trim())
    .filter((l) => l && !/^option \w+$/i.test(l))
    .slice(0, 6);
  const [picked, setPicked] = React.useState<string | null>(null);
  const name = React.useId();

  const choose = (o: string) => {
    if (picked) return;
    setPicked(o);
    // let the pulse play, then send it
    setTimeout(() => window.dispatchEvent(new CustomEvent("spark-choose", { detail: o })), 350);
  };

  return (
    <div className="uv-radio-input my-3" role="radiogroup">
      {options.map((o) => (
        <label key={o} className="uv-radio-label">
          <input
            type="radio"
            name={name}
            value={o}
            checked={picked === o}
            disabled={picked !== null && picked !== o}
            onChange={() => choose(o)}
          />
          <p className="uv-radio-text">{o}</p>
        </label>
      ))}
    </div>
  );
}

export default ChoicesCard;
