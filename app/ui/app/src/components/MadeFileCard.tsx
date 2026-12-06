// Spark AI: shown in the chat when the AI saves a file with make_file
import { DocumentIcon, ArrowTopRightOnSquareIcon } from "@heroicons/react/24/outline";
import { openFileInPanel } from "./FilePanel";

export function MadeFileCard({ path }: { path: string }) {
  const name = path.split("/").pop() ?? path;
  const ext = (name.split(".").pop() ?? "").toUpperCase();
  return (
    <button
      onClick={() => openFileInPanel(path)}
      className="my-2 flex w-full max-w-md items-center gap-3 rounded-2xl border border-violet-400/25 bg-violet-500/[0.07] p-3 text-left transition-colors hover:bg-violet-500/15"
    >
      <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-gradient-to-br from-violet-500/40 to-fuchsia-500/30">
        <DocumentIcon className="h-5 w-5 text-white" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-semibold text-neutral-800 dark:text-white">{name}</span>
        <span className="block text-xs text-neutral-500 dark:text-neutral-400">{ext} file · saved in AI Files · click to open</span>
      </span>
      <ArrowTopRightOnSquareIcon className="h-4 w-4 text-neutral-400" />
    </button>
  );
}
