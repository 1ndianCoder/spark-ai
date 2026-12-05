// Spark AI logo: a glowing four-point spark with a violet → pink → amber gradient,
// a soft breathing halo, a slowly turning ring and two little sparks that twinkle.
interface LogoProps {
  size?: number;
  containerClassName?: string;
  showBackground?: boolean;
}

// a four-point spark centred on (cx, cy) with radius r; the curves pinch in towards the middle
const spark = (cx: number, cy: number, r: number, pinch = 0.16) => {
  const p = r * pinch;
  return `M${cx} ${cy - r} C${cx + p} ${cy - p} ${cx + p} ${cy - p} ${cx + r} ${cy}
    C${cx + p} ${cy + p} ${cx + p} ${cy + p} ${cx} ${cy + r}
    C${cx - p} ${cy + p} ${cx - p} ${cy + p} ${cx - r} ${cy}
    C${cx - p} ${cy - p} ${cx - p} ${cy - p} ${cx} ${cy - r}Z`;
};

export default function Logo({
  size = 60,
  containerClassName = "mb-8",
  showBackground = true,
}: LogoProps = {}) {
  const s = Math.round(size * 1.6); // a bit bigger than the old logo, so the glow has room
  return (
    <div className={`flex justify-center select-none ${containerClassName}`}>
      <style>{`
        @keyframes spark-breathe { 0%,100% { transform: scale(1); } 50% { transform: scale(1.06); } }
        @keyframes spark-halo { 0%,100% { opacity: .55; transform: scale(.92); } 50% { opacity: .95; transform: scale(1.08); } }
        @keyframes spark-twinkle { 0%,100% { opacity: .25; transform: scale(.6) rotate(0deg); } 50% { opacity: 1; transform: scale(1) rotate(45deg); } }
        @keyframes spark-spin { to { transform: rotate(360deg); } }
        .spark-logo * { transform-box: fill-box; transform-origin: center; }
        @media (prefers-reduced-motion: reduce) { .spark-logo * { animation: none !important; } }
      `}</style>
      <svg
        className="spark-logo select-none"
        width={s}
        height={s}
        viewBox="0 0 200 200"
        xmlns="http://www.w3.org/2000/svg"
        aria-label="Spark AI"
      >
        <defs>
          <linearGradient id="spark-fill" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stopColor="#a78bfa" />
            <stop offset="55%" stopColor="#e879f9" />
            <stop offset="100%" stopColor="#fbbf24" />
          </linearGradient>
          <radialGradient id="spark-glow">
            <stop offset="0%" stopColor="#c084fc" stopOpacity=".9" />
            <stop offset="45%" stopColor="#a855f7" stopOpacity=".35" />
            <stop offset="100%" stopColor="#7c3aed" stopOpacity="0" />
          </radialGradient>
          <linearGradient id="spark-shine" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#fff" stopOpacity=".75" />
            <stop offset="60%" stopColor="#fff" stopOpacity="0" />
          </linearGradient>
          <filter id="spark-blur" x="-50%" y="-50%" width="200%" height="200%">
            <feGaussianBlur stdDeviation="4" />
          </filter>
        </defs>

        {showBackground && (
          <circle cx="100" cy="100" r="64" fill="url(#spark-glow)" style={{ animation: "spark-halo 3.2s ease-in-out infinite" }} />
        )}

        {/* a faint dotted ring of light slowly turning behind the spark */}
        <g style={{ animation: "spark-spin 14s linear infinite" }}>
          <circle cx="100" cy="100" r="54" fill="none" stroke="url(#spark-fill)" strokeWidth="1.2" strokeDasharray="2 10" opacity=".45" />
        </g>

        <g style={{ animation: "spark-breathe 3.2s ease-in-out infinite" }}>
          <path d={spark(100, 100, 46)} fill="url(#spark-fill)" filter="url(#spark-blur)" opacity=".8" />
          <path d={spark(100, 100, 46)} fill="url(#spark-fill)" />
          <path d={spark(100, 100, 46)} fill="url(#spark-shine)" />
          <circle cx="100" cy="100" r="5" fill="#fff" opacity=".9" />
        </g>

        <path d={spark(152, 52, 13)} fill="#f5d0fe" style={{ animation: "spark-twinkle 2.4s ease-in-out infinite" }} />
        <path d={spark(52, 148, 8)} fill="#fde68a" style={{ animation: "spark-twinkle 2.4s ease-in-out 1.2s infinite" }} />
      </svg>
    </div>
  );
}
