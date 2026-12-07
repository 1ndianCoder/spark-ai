// Spark AI: thumbs up / down. Ratings stay on this Mac and teach Spark what you like.
import { HandThumbUpIcon, HandThumbDownIcon } from "@heroicons/react/24/outline";
import {
  HandThumbUpIcon as ThumbUpSolid,
  HandThumbDownIcon as ThumbDownSolid,
} from "@heroicons/react/24/solid";
import { useState } from "react";
import { API_BASE } from "@/lib/config";

const key = (prompt: string, answer: string) =>
  "spark-rate:" + prompt.length + ":" + answer.length + ":" + answer.slice(0, 60);

function saved(prompt: string, answer: string): boolean | null {
  try {
    const v = localStorage.getItem(key(prompt, answer));
    return v === null ? null : v === "1";
  } catch {
    return null;
  }
}

export default function RateButtons({
  prompt,
  answer,
  model,
}: {
  prompt: string;
  answer: string;
  model?: string;
}) {
  const [rating, setRating] = useState<boolean | null>(() => saved(prompt, answer));

  const rate = async (good: boolean) => {
    const next = rating === good ? null : good; // clicking the same thumb again clears it
    setRating(next);
    try {
      if (next === null) localStorage.removeItem(key(prompt, answer));
      else localStorage.setItem(key(prompt, answer), next ? "1" : "0");
    } catch {
      /* private mode */
    }
    await fetch(`${API_BASE}/api/v1/rate`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ prompt, answer, good: next, model }),
    }).catch(() => {});
  };

  const btn =
    "p-1.5 rounded-md text-neutral-500 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors";
  const Up = rating === true ? ThumbUpSolid : HandThumbUpIcon;
  const Down = rating === false ? ThumbDownSolid : HandThumbDownIcon;
  return (
    <>
      <button className={btn} title="Good answer" onClick={() => rate(true)}>
        <Up className="h-4 w-4" />
      </button>
      <button className={btn} title="Bad answer" onClick={() => rate(false)}>
        <Down className="h-4 w-4" />
      </button>
    </>
  );
}
