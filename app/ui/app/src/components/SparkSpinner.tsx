// Spark AI: the little spark that shows while the AI is thinking or loading.
// It spins and breathes with a violet → pink → gold glow; still when `active` is false.

const SPARK = "M12 1 C13.7 10.3 13.7 10.3 23 12 C13.7 13.7 13.7 13.7 12 23 C10.3 13.7 10.3 13.7 1 12 C10.3 10.3 10.3 10.3 12 1Z";

export function SparkIcon({ size = 16, active = true, className = "" }: { size?: number; active?: boolean; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      className={`spark-icon ${active ? "spark-icon-active" : ""} ${className}`}
      aria-hidden
    >
      <defs>
        <linearGradient id="spark-icon-fill" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#a78bfa" />
          <stop offset=".55" stopColor="#e879f9" />
          <stop offset="1" stopColor="#fbbf24" />
        </linearGradient>
      </defs>
      <path d={SPARK} fill="url(#spark-icon-fill)" />
    </svg>
  );
}

// the waiting loader while Spark thinks or loads the model
// From Uiverse.io by alexruix - https://uiverse.io/alexruix/big-octopus-60
// MIT License, Copyright (c) alexruix (Alex Ruiz)
export function SparkSpinner({ label = "Thinking" }: { label?: string }) {
  const word = /load/i.test(label) ? "loading" : "thinking";
  return (
    <div className="uv-loader mt-2 self-start" role="status" aria-label={label} title={label}>
      <span className="uv-loader-text">{word}</span>
      <span className="uv-load"></span>
    </div>
  );
}
