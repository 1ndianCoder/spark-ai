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

// the waiting bubble: a spinning spark, two tiny twinkles and a label
export function SparkSpinner({ label = "Thinking" }: { label?: string }) {
  return (
    <div className="spark-spinner mt-2 flex items-center gap-2.5 self-start rounded-full bg-neutral-100 py-2 pl-3 pr-4 dark:bg-neutral-800">
      <span className="relative grid h-6 w-6 place-items-center">
        <span className="spark-halo absolute inset-0 rounded-full" />
        <SparkIcon size={18} />
        <svg className="spark-twinkle absolute -right-1 -top-1" width="7" height="7" viewBox="0 0 24 24" aria-hidden>
          <path d={SPARK} fill="#f5d0fe" />
        </svg>
        <svg className="spark-twinkle spark-twinkle-late absolute -bottom-0.5 -left-1" width="5" height="5" viewBox="0 0 24 24" aria-hidden>
          <path d={SPARK} fill="#fde68a" />
        </svg>
      </span>
      <span className="spark-label text-sm text-neutral-500 dark:text-neutral-400">{label}</span>
    </div>
  );
}
