// Spark AI: Council mode. Two agents (Spark and Forge) brainstorm, rate each other's ideas
// and improve the winner together. The on/off switch is remembered on this Mac.
import { useEffect, useState } from "react";

const KEY = "spark.council";
const EVENT = "spark-council-change";

export function councilEnabled(): boolean {
  try {
    return localStorage.getItem(KEY) === "1";
  } catch {
    return false;
  }
}

export function setCouncilEnabled(on: boolean) {
  try {
    localStorage.setItem(KEY, on ? "1" : "0");
  } catch {
    // storage unavailable: the switch just won't be remembered
  }
  window.dispatchEvent(new Event(EVENT));
}

export function useCouncil(): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(councilEnabled);
  useEffect(() => {
    const sync = () => setOn(councilEnabled());
    window.addEventListener(EVENT, sync);
    return () => window.removeEventListener(EVENT, sync);
  }, []);
  return [on, setCouncilEnabled];
}

// A council's work, shown in the thinking area, starts with Spark's idea.
export function isCouncilThinking(thinking: string): boolean {
  return thinking.startsWith("**Spark's idea**");
}
