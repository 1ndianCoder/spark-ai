// Ollama Custom: Settings › Your computer. Two switches, both off until you turn them on:
// let local models use your files, and let them see and use your windows.
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Field, Label, Description } from "@/components/ui/fieldset";
import { Switch } from "@/components/ui/switch";
import { API_BASE } from "@/lib/config";

type Config = { files: boolean; windows: boolean; code: boolean; school: boolean; terminal: boolean; apps: boolean };

export default function LocalToolsSettings() {
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ["custom-config"],
    queryFn: async () => (await (await fetch(`${API_BASE}/api/v1/custom`)).json()) as Config,
  });
  const cfg = data ?? { files: false, windows: false, code: false, school: false, terminal: false, apps: false };
  const set = async (patch: Partial<Config>) => {
    await fetch(`${API_BASE}/api/v1/custom`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ...cfg, ...patch }),
    });
    qc.invalidateQueries({ queryKey: ["custom-config"] });
  };
  return (
    <section aria-labelledby="computer-heading" className="space-y-2">
      <h2
        id="computer-heading"
        className="px-1 text-xs font-medium uppercase tracking-wider text-neutral-400 dark:text-neutral-500"
      >
        Your computer
      </h2>
      <div className="overflow-hidden rounded-xl bg-white dark:bg-neutral-800">
        <div className="space-y-4 p-4">
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Let local models use my files</Label>
                <Description>
                  Search and read files in your home folder (never app data or hidden files), and
                  save new files in Documents › AI Files. Nothing is ever replaced or deleted.
                  Cloud models never get this.
                </Description>
              </div>
              <Switch checked={cfg.files} onChange={(v) => void set({ files: v })} />
            </div>
          </Field>
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Let local models see and use my windows</Label>
                <Description>
                  Look at any open window and click, drag and type in it, e.g. sorting emails in
                  Outlook. Anything that deletes, sends, buys or signs out is refused. Needs a
                  vision model (like qwen3-vl) and, once, Screen Recording and Accessibility for
                  Spark AI in System Settings › Privacy &amp; Security. Cloud models never get this.
                </Description>
              </div>
              <Switch checked={cfg.windows} onChange={(v) => void set({ windows: v })} />
            </div>
          </Field>
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Let local models run code and make zips</Label>
                <Description>
                  Code runs in a sandbox: no internet, it can only write in AI Files › Code, and
                  it stops after 30 seconds. Changing a file backs up the old version to AI Files
                  › Backups first. Zips go in AI Files with instructions inside.
                </Description>
              </div>
              <Switch checked={cfg.code} onChange={(v) => void set({ code: v })} />
            </div>
          </Field>
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Let local models use the terminal</Label>
                <Description>
                  Run commands, install apps with Homebrew, use GitHub (through the gh tool you're
                  signed in to) and start dev servers in the background. Anything that changes
                  something waits for you to click Allow. Never allowed: sudo, turning off Mac
                  security, wiping disks, handling passwords or deleting GitHub repos.
                </Description>
              </div>
              <Switch checked={cfg.terminal} onChange={(v) => void set({ terminal: v })} />
            </div>
          </Field>
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Let local models use my other apps</Label>
                <Description>
                  Search, read and make notes in Apple Notes, write Outlook email drafts (you
                  always press Send yourself) and open apps or websites. Works in the background
                  while you do other things. macOS asks once per app.
                </Description>
              </div>
              <Switch checked={cfg.apps} onChange={(v) => void set({ apps: v })} />
            </div>
          </Field>
          <Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label>Include my timetable</Label>
                <Description>
                  Your next school days from the Edval sync, so you can ask "what do I have
                  tomorrow?". Local models only.
                </Description>
              </div>
              <Switch checked={cfg.school} onChange={(v) => void set({ school: v })} />
            </div>
          </Field>
        </div>
      </div>
    </section>
  );
}
