import { forwardRef } from "react";

// Spark AI: switches Council mode on and off (styled like the web search button)
const SPARK = "M12 1 C13.7 10.3 13.7 10.3 23 12 C13.7 13.7 13.7 13.7 12 23 C10.3 13.7 10.3 13.7 1 12 C10.3 10.3 10.3 10.3 12 1Z";

interface ButtonProps {
  isActive: boolean;
  // a file is attached: Council doesn't run on those messages, so the button is greyed out
  paused?: boolean;
  onToggle: () => void;
}

export const CouncilButton = forwardRef<HTMLButtonElement, ButtonProps>(
  function CouncilButton({ isActive, paused = false, onToggle }, ref) {
    return (
      <button
        ref={ref}
        type="button"
        title={
          paused
            ? "Council doesn't run on messages with files attached: this one gets a normal reply"
            : isActive
            ? "Council on: Spark and Forge brainstorm, rate and improve each answer together"
            : "Council off: click so Spark and Forge work on each answer together"
        }
        aria-pressed={isActive}
        onClick={onToggle}
        className={`select-none flex items-center justify-center rounded-full h-9 w-9 bg-white dark:bg-neutral-700 focus:outline-none focus:ring-2 focus:ring-blue-500 cursor-pointer transition-all whitespace-nowrap border border-transparent ${paused ? "opacity-40" : ""} ${
          isActive && !paused
            ? "text-[rgba(0,115,255,1)] dark:text-[rgba(70,155,255,1)]"
            : "text-neutral-500 dark:text-neutral-400"
        }`}
      >
        {/* two sparks: the two agents */}
        <svg className="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round">
          <path d={SPARK} transform="translate(1 3) scale(0.62)" />
          <path d={SPARK} transform="translate(10 6) scale(0.56)" />
        </svg>
      </button>
    );
  },
);
