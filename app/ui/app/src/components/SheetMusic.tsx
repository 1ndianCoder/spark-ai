// Ollama Custom: draws ```abc code blocks (ABC music notation) as real sheet music, using
// abcjs. Display only: nothing is downloaded or played.
import React, { useEffect, useRef, useState } from "react";
import CopyButton from "@/components/CopyButton";

const SheetMusic = React.memo(({ abc }: { abc: string }) => {
  const paper = useRef<HTMLDivElement>(null);
  const [showText, setShowText] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    // loaded only when a chat has music in it, so the rest of the app stays light
    import("abcjs")
      .then((abcjs) => {
        if (cancelled || !paper.current) return;
        try {
          const tunes = abcjs.renderAbc(paper.current, abc, {
            responsive: "resize",
            add_classes: true,
            paddingtop: 8,
            paddingbottom: 8,
            paddingleft: 8,
            paddingright: 8,
          });
          const warnings = tunes?.[0]?.warnings ?? [];
          setError(tunes?.[0]?.lines?.length ? null : warnings.length ? "The notes couldn't be read" : null);
        } catch (e) {
          setError("The notes couldn't be read");
        }
      })
      .catch(() => setError("Couldn't load the sheet music drawer"));
    return () => {
      cancelled = true;
    };
  }, [abc]);

  const title = (abc.match(/^T:\s*(.+)$/m) || [])[1];
  return (
    <div className="my-6 overflow-hidden rounded-2xl bg-neutral-100 dark:bg-neutral-800">
      <div className="flex select-none items-center">
        <div className="px-4 py-2 font-mono text-[13px] text-neutral-500 dark:text-neutral-400">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="mr-1 inline-block -translate-y-px" aria-hidden><path d="M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z" /></svg>sheet music{title ? ` · ${title}` : ""}
        </div>
        <button
          type="button"
          onClick={() => setShowText((v) => !v)}
          className="ml-auto px-3 py-2 text-[13px] text-neutral-500 hover:text-neutral-800 dark:text-neutral-400 dark:hover:text-neutral-100"
        >
          {showText ? "Hide notes" : "Show notes"}
        </button>
        <CopyButton
          content={abc}
          showLabels={true}
          className="copy-button bg-neutral-100 text-neutral-500 dark:bg-neutral-800 dark:text-neutral-400"
        />
      </div>
      {/* staff on white so it reads like paper in light and dark mode */}
      <div className="mx-3 mb-3 rounded-xl bg-white p-2 text-black">
        <div ref={paper} />
        {error && <p className="px-2 pb-2 text-sm text-red-600">{error}</p>}
      </div>
      {showText && (
        <pre className="m-0 overflow-x-auto p-4 pt-0 font-mono text-sm text-neutral-700 dark:text-neutral-200">{abc}</pre>
      )}
    </div>
  );
});

export default SheetMusic;
