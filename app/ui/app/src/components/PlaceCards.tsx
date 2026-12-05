// Spark AI: cards for the maps and reviews tools.
//  - ReviewsCard (place_reviews): big star score, a chip per source (Uber Eats, Google,
//    Tripadvisor…), and what reviewers liked and didn't, each quote linking to where it's from.
//  - PlacesCard (find_places): the places found, with hours, website and a map link.
import React from "react";

type Rating = { source: string; stars: number; count?: string; url: string };
type Quote = { text: string; source: string; url: string };
export type Reviews = { name: string; area?: string; average?: number; ratings: Rating[]; good: Quote[]; bad: Quote[]; note?: string };
type Place = { name: string; kind?: string; cuisine?: string; address?: string; opening_hours?: string; website?: string; phone?: string; map_link: string };
export type Places = { area: string; places: Place[]; note?: string };

const SOURCE_COLOUR: Record<string, string> = {
  "Uber Eats": "#06c167",
  Google: "#4285f4",
  Tripadvisor: "#34e0a1",
  Zomato: "#e23744",
  Yelp: "#d32323",
  DoorDash: "#ff3008",
  Menulog: "#ff8000",
};

function Stars({ value, size = 18 }: { value: number; size?: number }) {
  return (
    <span className="inline-flex" aria-label={`${value} out of 5 stars`}>
      {[0, 1, 2, 3, 4].map((i) => {
        const fill = Math.max(0, Math.min(1, value - i)) * 100;
        return (
          <svg key={i} width={size} height={size} viewBox="0 0 24 24">
            <defs>
              <linearGradient id={`star-${i}-${fill}`}>
                <stop offset={`${fill}%`} stopColor="#fbbf24" />
                <stop offset={`${fill}%`} stopColor="rgba(255,255,255,.15)" />
              </linearGradient>
            </defs>
            <path
              d="M12 2.5l2.9 6.1 6.6.8-4.9 4.6 1.3 6.6L12 17.3l-5.9 3.3 1.3-6.6-4.9-4.6 6.6-.8z"
              fill={`url(#star-${i}-${fill})`}
            />
          </svg>
        );
      })}
    </span>
  );
}

function verdict(avg?: number, good = 0, bad = 0) {
  if (avg === undefined || avg === 0) return good > bad ? { text: "People mostly like it", colour: "#4ade80" } : bad > good ? { text: "Mixed to poor reviews", colour: "#f87171" } : { text: "Not many reviews found", colour: "#a3a3a3" };
  if (avg >= 4.5) return { text: "Loved by reviewers", colour: "#4ade80" };
  if (avg >= 4) return { text: "Very good", colour: "#86efac" };
  if (avg >= 3.5) return { text: "Pretty good, some complaints", colour: "#facc15" };
  return { text: "Mixed reviews", colour: "#f87171" };
}

function QuoteList({ title, items, colour, icon }: { title: string; items: Quote[]; colour: string; icon: string }) {
  return (
    <div className="flex-1 min-w-[15rem] rounded-xl p-3" style={{ background: `${colour}14`, border: `1px solid ${colour}33` }}>
      <div className="mb-2 text-sm font-semibold" style={{ color: colour }}>
        {icon} {title}
      </div>
      {items.length === 0 ? (
        <p className="text-xs text-neutral-400">Nothing found.</p>
      ) : (
        <ul className="space-y-2">
          {items.map((q, i) => (
            <li key={i} className="text-[13px] leading-snug text-neutral-200">
              “{q.text}”
              <a href={q.url} target="_blank" rel="noreferrer" className="ml-1 text-[11px] text-neutral-400 hover:underline">
                ({q.source})
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export const ReviewsCard = React.memo(({ data }: { data: Reviews }) => {
  const v = verdict(data.average, data.good?.length, data.bad?.length);
  return (
    <div className="my-3 rounded-2xl border border-white/10 bg-white/[0.04] p-4 text-neutral-100 shadow-lg">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex h-16 w-16 flex-col items-center justify-center rounded-2xl bg-gradient-to-br from-violet-500/40 to-fuchsia-500/30">
          <span className="text-2xl font-bold">{data.average ? data.average.toFixed(1) : "–"}</span>
          <span className="text-[10px] text-neutral-300">out of 5</span>
        </div>
        <div className="min-w-0 flex-1">
          <div className="truncate text-lg font-semibold">{data.name}</div>
          {data.area && <div className="text-xs text-neutral-400">{data.area}</div>}
          <div className="mt-1 flex items-center gap-2">
            {data.average ? <Stars value={data.average} /> : null}
            <span className="text-sm font-medium" style={{ color: v.colour }}>
              {v.text}
            </span>
          </div>
        </div>
      </div>

      {data.ratings?.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-2">
          {data.ratings.map((r) => (
            <a
              key={r.source}
              href={r.url}
              target="_blank"
              rel="noreferrer"
              className="flex items-center gap-1.5 rounded-full px-3 py-1 text-xs hover:brightness-125"
              style={{ background: `${SOURCE_COLOUR[r.source] ?? "#a78bfa"}22`, border: `1px solid ${SOURCE_COLOUR[r.source] ?? "#a78bfa"}55` }}
            >
              <span className="h-2 w-2 rounded-full" style={{ background: SOURCE_COLOUR[r.source] ?? "#a78bfa" }} />
              <span className="font-medium">{r.source}</span>
              <span>★ {r.stars.toFixed(1)}</span>
              {r.count && <span className="text-neutral-400">({r.count})</span>}
            </a>
          ))}
        </div>
      )}

      <div className="mt-3 flex flex-wrap gap-3">
        <QuoteList title="Why it's good" items={data.good ?? []} colour="#4ade80" icon="👍" />
        <QuoteList title="Why it's bad" items={data.bad ?? []} colour="#f87171" icon="👎" />
      </div>
      {data.note && <p className="mt-2 text-xs text-neutral-400">ℹ️ {data.note}</p>}
    </div>
  );
});

export const PlacesCard = React.memo(({ data }: { data: Places }) => (
  <div className="my-3 rounded-2xl border border-white/10 bg-white/[0.04] p-4 text-neutral-100">
    <div className="mb-2 text-sm font-semibold">📍 Places near {data.area?.split(",").slice(0, 2).join(",")}</div>
    {data.places?.length ? (
      <div className="grid gap-2 sm:grid-cols-2">
        {data.places.map((p, i) => (
          <div key={i} className="rounded-xl bg-white/[0.05] p-3 text-[13px]">
            <div className="font-semibold">{p.name}</div>
            <div className="text-xs text-neutral-400 capitalize">{[p.cuisine?.replace(/;/g, ", "), p.kind?.replace(/_/g, " ")].filter(Boolean).join(" · ")}</div>
            {p.address && <div className="mt-1 text-xs">{p.address}</div>}
            {p.opening_hours && <div className="mt-1 text-xs text-neutral-300">🕒 {p.opening_hours}</div>}
            <div className="mt-2 flex gap-3 text-xs">
              <a href={p.map_link} target="_blank" rel="noreferrer" className="text-violet-300 hover:underline">
                Open in Maps
              </a>
              {p.website && (
                <a href={p.website} target="_blank" rel="noreferrer" className="text-violet-300 hover:underline">
                  Website
                </a>
              )}
            </div>
          </div>
        ))}
      </div>
    ) : null}
    {data.note && <p className="mt-2 text-xs text-neutral-400">ℹ️ {data.note}</p>}
  </div>
));
