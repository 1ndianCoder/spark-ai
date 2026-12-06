// Spark AI: cards for the maps and reviews tools.
//  - ReviewsCard (place_reviews): big star score, a chip per source (Uber Eats, Google,
//    Tripadvisor…), and what reviewers liked and didn't, each quote linking to where it's from.
//  - PlacesCard (find_places): the places found, with hours, website and a map link.
import React from "react";

type Rating = { source: string; stars: number; count?: string; url: string };
type Quote = { text: string; source: string; url: string };
export type Reviews = { name: string; area?: string; average?: number; ratings: Rating[]; good: Quote[]; bad: Quote[]; note?: string };
type Place = {
  name: string;
  kind?: string;
  cuisine?: string;
  address?: string;
  opening_hours?: string;
  website?: string;
  phone?: string;
  map_link: string;
  lat?: number;
  lon?: number;
  distance_m?: number;
  stars?: number;
  reviews?: string;
  rated_on?: string;
  rated_url?: string;
};
export type Places = { area: string; lat?: number; lon?: number; places: Place[]; note?: string };


// small line icons (no emojis)
const Icon = ({ d, size = 14, className = "" }: { d: string; size?: number; className?: string }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={`inline-block shrink-0 ${className}`} aria-hidden>
    <path d={d} />
  </svg>
);
const PIN = "M12 21s7-6.2 7-11.5A7 7 0 0 0 5 9.5C5 14.8 12 21 12 21zM12 12a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z";
const UP = "M7 10v11M15 5.9 14 10h5.8a2 2 0 0 1 2 2.4l-1.4 7A2 2 0 0 1 18.4 21H7V10l4-8a3 3 0 0 1 4 3.9z";
const DOWN = "M17 14V3M9 18.1 10 14H4.2a2 2 0 0 1-2-2.4l1.4-7A2 2 0 0 1 5.6 3H17v11l-4 8a3 3 0 0 1-4-3.9z";
const INFO = "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 16v-4M12 8h.01";
const CLOCK = "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 6v6l4 2";
const STAR = "M12 2.5l2.9 6.1 6.6.8-4.9 4.6 1.3 6.6L12 17.3l-5.9 3.3 1.3-6.6-4.9-4.6 6.6-.8z";
const Star = ({ size = 11 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" className="inline-block shrink-0" aria-hidden>
    <path d={STAR} fill="#fbbf24" />
  </svg>
);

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

function QuoteList({ title, items, colour, icon }: { title: string; items: Quote[]; colour: string; icon: React.ReactNode }) {
  return (
    <div className="flex-1 min-w-[15rem] rounded-xl p-3" style={{ background: `${colour}14`, border: `1px solid ${colour}33` }}>
      <div className="mb-2 text-sm font-semibold" style={{ color: colour }}>
        <span className="inline-flex items-center gap-1.5">
          {icon} {title}
        </span>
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
              <span className="inline-flex items-center gap-0.5"><Star /> {r.stars.toFixed(1)}</span>
              {r.count && <span className="text-neutral-400">({r.count})</span>}
            </a>
          ))}
        </div>
      )}

      {/* only show the good/bad boxes when there's something to put in them */}
      {(data.good?.length ?? 0) + (data.bad?.length ?? 0) > 0 && (
        <div className="mt-3 flex flex-wrap gap-3">
          <QuoteList title="Why it's good" items={data.good ?? []} colour="#4ade80" icon={<Icon d={UP} />} />
          <QuoteList title="Why it's bad" items={data.bad ?? []} colour="#f87171" icon={<Icon d={DOWN} />} />
        </div>
      )}
      {data.note && <p className="mt-2 flex items-center gap-1.5 text-xs text-neutral-400"><Icon d={INFO} size={12} /> {data.note}</p>}
    </div>
  );
});

// ---- the map ----------------------------------------------------------------------------
// Dark map tiles (Esri's free basemap: no key, no account) with a numbered pin per place.
const TILE = 256;
const px = (lat: number, lon: number, z: number) => {
  const n = TILE * 2 ** z;
  const s = Math.sin((lat * Math.PI) / 180);
  return { x: ((lon + 180) / 360) * n, y: (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * n };
};

function pinColour(stars?: number) {
  if (!stars) return "#a78bfa";
  if (stars >= 4.5) return "#22c55e";
  if (stars >= 4) return "#84cc16";
  if (stars >= 3.5) return "#facc15";
  return "#f87171";
}

function PlacesMap({ centre, places, hover, setHover }: { centre: { lat: number; lon: number }; places: (Place & { n: number })[]; hover: number | null; setHover: (n: number | null) => void }) {
  const W = 640;
  const H = 280;
  const pts = [centre, ...places.map((p) => ({ lat: p.lat!, lon: p.lon! }))];
  // the closest zoom that fits every pin with some room around it
  let z = 16; // the dark basemap goes up to zoom 16
  for (; z > 10; z--) {
    const ps = pts.map((p) => px(p.lat, p.lon, z));
    const w = Math.max(...ps.map((p) => p.x)) - Math.min(...ps.map((p) => p.x));
    const h = Math.max(...ps.map((p) => p.y)) - Math.min(...ps.map((p) => p.y));
    if (w < W - 90 && h < H - 80) break;
  }
  const ps = pts.map((p) => px(p.lat, p.lon, z));
  const mid = { x: (Math.max(...ps.map((p) => p.x)) + Math.min(...ps.map((p) => p.x))) / 2, y: (Math.max(...ps.map((p) => p.y)) + Math.min(...ps.map((p) => p.y))) / 2 };
  const left = mid.x - W / 2;
  const top = mid.y - H / 2;
  const tiles: { x: number; y: number }[] = [];
  for (let tx = Math.floor(left / TILE); tx <= Math.floor((left + W) / TILE); tx++)
    for (let ty = Math.floor(top / TILE); ty <= Math.floor((top + H) / TILE); ty++) tiles.push({ x: tx, y: ty });
  const c = px(centre.lat, centre.lon, z);
  return (
    <div className="relative mb-3 w-full overflow-hidden rounded-xl border border-white/10" style={{ height: H, maxWidth: W, background: "#1b1b1f" }}>
      <div className="absolute" style={{ left: "50%", top: 0, width: W, height: H, transform: "translateX(-50%)" }}>
        {tiles.map((t) => (
          <img
            key={`${t.x},${t.y}`}
            src={`https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/${z}/${t.y}/${t.x}`}
            alt=""
            draggable={false}
            className="absolute select-none"
            style={{ left: t.x * TILE - left, top: t.y * TILE - top, width: TILE, height: TILE }}
          />
        ))}
        {/* where you searched */}
        <div className="absolute" style={{ left: c.x - left - 7, top: c.y - top - 7 }}>
          <div className="h-3.5 w-3.5 rounded-full border-2 border-white bg-sky-400 shadow-[0_0_0_6px_rgba(56,189,248,.25)]" />
        </div>
        {places.map((p) => {
          const q = px(p.lat!, p.lon!, z);
          const on = hover === p.n;
          return (
            <div
              key={p.n}
              className="absolute cursor-pointer transition-transform"
              style={{ left: q.x - left - 13, top: q.y - top - 30, transform: on ? "scale(1.25)" : undefined, zIndex: on ? 20 : 10 }}
              onMouseEnter={() => setHover(p.n)}
              onMouseLeave={() => setHover(null)}
              onClick={() => window.open(p.map_link, "_blank")}
            >
              <svg width="26" height="32" viewBox="0 0 26 32">
                <path d="M13 31s11-10.2 11-18A11 11 0 0 0 2 13c0 7.8 11 18 11 18z" fill={pinColour(p.stars)} stroke="rgba(0,0,0,.5)" />
                <text x="13" y="17" textAnchor="middle" fontSize="11" fontWeight="700" fill="#111">
                  {p.n}
                </text>
              </svg>
              {on && (
                <div className="absolute left-1/2 top-[-30px] -translate-x-1/2 whitespace-nowrap rounded-md bg-black/85 px-2 py-1 text-[11px] text-white">
                  {p.name}
                  {p.stars ? (
                    <span className="ml-1.5 inline-flex items-center gap-0.5">
                      <Star size={10} /> {p.stars.toFixed(1)}
                    </span>
                  ) : null}
                </div>
              )}
            </div>
          );
        })}
      </div>
      <div className="absolute bottom-1 right-2 text-[9px] text-neutral-400">© Esri, OpenStreetMap</div>
    </div>
  );
}

const far = (m?: number) => (!m ? "" : m < 1000 ? `${Math.round(m / 10) * 10} m` : `${(m / 1000).toFixed(1)} km`);

export const PlacesCard = React.memo(({ data }: { data: Places }) => {
  const [hover, setHover] = React.useState<number | null>(null);
  const places = (data.places ?? []).map((p, i) => ({ ...p, n: i + 1 }));
  const onMap = places.filter((p) => p.lat && p.lon);
  return (
    <div className="my-3 rounded-2xl border border-white/10 bg-white/[0.04] p-4 text-neutral-100">
      <div className="mb-3 flex items-baseline justify-between gap-2">
        <div className="flex items-center gap-1.5 text-sm font-semibold"><Icon d={PIN} className="text-violet-300" /> {places.length} places near {data.area?.split(",").slice(0, 2).join(",")}</div>
        {places.some((p) => p.stars) && <div className="text-[11px] text-neutral-400">best rated first</div>}
      </div>
      {data.lat && data.lon && onMap.length > 0 ? <PlacesMap centre={{ lat: data.lat, lon: data.lon }} places={onMap} hover={hover} setHover={setHover} /> : null}
      {places.length ? (
        <div className="grid gap-2 sm:grid-cols-2">
          {places.map((p) => (
            <div
              key={p.n}
              onMouseEnter={() => setHover(p.n)}
              onMouseLeave={() => setHover(null)}
              className={`rounded-xl p-3 text-[13px] transition-colors ${hover === p.n ? "bg-white/[0.10]" : "bg-white/[0.05]"}`}
            >
              <div className="flex items-start gap-2">
                <span className="mt-0.5 grid h-5 w-5 shrink-0 place-items-center rounded-full text-[11px] font-bold text-black" style={{ background: pinColour(p.stars) }}>
                  {p.n}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="font-semibold leading-tight">{p.name}</div>
                  <div className="text-xs capitalize text-neutral-400">
                    {[p.cuisine?.replace(/;/g, ", "), p.kind?.replace(/_/g, " "), far(p.distance_m)].filter(Boolean).join(" · ")}
                  </div>
                </div>
              </div>
              {p.stars ? (
                <div className="mt-1.5 flex items-center gap-1.5 text-xs">
                  <Stars value={p.stars} size={13} />
                  <span className="font-semibold">{p.stars.toFixed(1)}</span>
                  {p.reviews && <span className="text-neutral-400">({p.reviews})</span>}
                  {p.rated_on && (
                    <a href={p.rated_url} target="_blank" rel="noreferrer" className="text-neutral-400 hover:underline">
                      on {p.rated_on}
                    </a>
                  )}
                </div>
              ) : (
                <div className="mt-1.5 text-xs text-neutral-500">No rating found</div>
              )}
              {p.address && <div className="mt-1 text-xs">{p.address}</div>}
              {p.opening_hours && <div className="mt-1 flex items-center gap-1.5 text-xs text-neutral-300"><Icon d={CLOCK} size={12} /> {p.opening_hours}</div>}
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
      {data.note && <p className="mt-2 flex items-center gap-1.5 text-xs text-neutral-400"><Icon d={INFO} size={12} /> {data.note}</p>}
    </div>
  );
});
