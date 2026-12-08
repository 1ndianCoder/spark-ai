// Spark AI: the "get Spark in your browser" card. Spark adds it (a ```sparkext block) when you ask
// for browser things and the extension isn't set up yet.
import React from "react";
import { API_BASE } from "@/lib/config";

const BROWSERS = [
  ["edge", "Edge"],
  ["chrome", "Chrome"],
  ["brave", "Brave"],
  ["arc", "Arc"],
] as const;

export function SparkExtensionCard() {
  const [connected, setConnected] = React.useState(false);
  const [step, setStep] = React.useState<"start" | "steps">("start");
  const [browser, setBrowser] = React.useState("Edge");

  React.useEffect(() => {
    let alive = true;
    const check = () =>
      fetch(`${API_BASE}/api/v1/spark/extension`)
        .then((r) => r.json())
        .then((d) => alive && setConnected(!!d.connected))
        .catch(() => {});
    check();
    const t = setInterval(check, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  const setUp = (id: string, name: string) => {
    setBrowser(name);
    setStep("steps");
    fetch(`${API_BASE}/api/v1/spark/extension/setup`, { method: "POST", body: JSON.stringify({ browser: id }) }).catch(() => {});
  };

  if (connected) {
    return (
      <div className="my-3 rounded-2xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-300">
        The Spark extension is connected. Press <b>⌘⌃P</b> in your browser to chat beside any page.
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-violet-500/30 bg-gradient-to-br from-violet-500/15 to-fuchsia-500/10 px-4 py-3 text-sm">
      <div className="mb-1 font-semibold text-white">Get Spark in your browser</div>
      <ul className="mb-3 list-disc pl-5 text-neutral-300">
        <li>Spark opens sites and reads pages for you, in a purple Spark tab group</li>
        <li>Chat beside any page with ⌘⌃P</li>
        <li>Ask about "this page" and Spark reads the tab you're on</li>
      </ul>
      {step === "start" ? (
        <div className="flex flex-wrap gap-2">
          {BROWSERS.map(([id, name]) => (
            <button
              key={id}
              type="button"
              onClick={() => setUp(id, name)}
              className="cursor-pointer rounded-full bg-violet-500 px-3 py-1 text-xs font-medium text-white hover:bg-violet-400"
            >
              Set up in {name}
            </button>
          ))}
        </div>
      ) : (
        <ol className="list-decimal pl-5 text-neutral-300">
          <li>In {browser}'s Extensions page (just opened), turn on <b>Developer mode</b>.</li>
          <li>Click <b>Load unpacked</b>.</li>
          <li>Pick the <b>spark</b> folder that just opened in Finder.</li>
          <li>Done! This card turns green when Spark sees it.</li>
        </ol>
      )}
    </div>
  );
}

export default SparkExtensionCard;
