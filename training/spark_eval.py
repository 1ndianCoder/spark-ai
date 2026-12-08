"""Spark AI test suite: asks Spark real questions through the browser helper (same path as the
extension) and checks the answers. Test chats are deleted afterwards.
  python3 training/spark_eval.py            run everything
  python3 training/spark_eval.py search     only tests whose name contains "search"
"""
import json, re, struct, subprocess, sys, time

BRIDGE = "/Applications/Spark AI.app/Contents/Resources/spark-bridge"
MODEL = "gemma4:e2b"
EMOJI = re.compile("[\U0001F300-\U0001FAFF\U00002600-\U000027BF\U0001F000-\U0001F2FF]")


class Spark:
    def __init__(self):
        self.p = subprocess.Popen([BRIDGE], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self.n = 0

    def _send(self, m):
        b = json.dumps(m).encode()
        self.p.stdin.write(struct.pack("<I", len(b)) + b)
        self.p.stdin.flush()

    def _recv(self):
        n = struct.unpack("<I", self.p.stdout.read(4))[0]
        return json.loads(self.p.stdout.read(n))

    def ask(self, prompts, search=None):
        """prompts: one message or a list (a conversation). Returns (last answer, tools used, links)."""
        if isinstance(prompts, str):
            prompts = [prompts]
        cid, answer, tools, links = "new", "", [], []
        for pr in prompts:
            self.n += 1
            s = bool(search) if search is not None else False
            self._send({"id": self.n, "method": "POST", "path": f"/api/v1/chat/{cid}",
                        "body": {"model": MODEL, "prompt": pr, "web_search": s, "no_auto_search": search is not None}})
            answer = ""
            while True:
                m = self._recv()
                line = m.get("line", "")
                if line.strip():
                    try:
                        e = json.loads(line)
                    except ValueError:
                        e = {}
                    ev = e.get("eventName")
                    if ev == "chat_created":
                        cid = e.get("chatId")
                    elif ev == "chat":
                        answer += e.get("content") or ""
                    elif ev == "tool_call" and e.get("toolCall"):
                        tools.append(e["toolCall"].get("function", {}).get("name", "?"))
                    elif ev == "assistant_with_tools":
                        for tc in e.get("toolCalls") or []:
                            tools.append(tc.get("function", {}).get("name", "?"))
                    if ev in ("tool", "tool_result", "tool_call"):
                        links += re.findall(r'https?://[^\s"\'\\<>)\]]+', line)
                if m.get("done"):
                    if m.get("status") != 200:
                        answer = f"[ERROR {m.get('status')}: {m.get('error')}]"
                    break
        if cid != "new":
            self.n += 1
            self._send({"id": self.n, "method": "DELETE", "path": f"/api/v1/chat/{cid}"})
            while not self._recv().get("done"):
                pass
        return answer.strip(), tools, links


# (name, prompt(s), check(answer, tools, links) -> problem or None)
def has(*words):
    return lambda a, t, l: None if all(w.lower() in a.lower() for w in words) else f"missing {words}"

def short(limit):
    return lambda a, t, l: None if len(a) <= limit else f"too long ({len(a)} chars)"

def no_emoji(a, t, l):
    return f"has emoji {EMOJI.findall(a)[:3]}" if EMOJI.search(a) else None

def searched(a, t, l):
    return None if t else "didn't use any tool"

def real_links(a, t, l):
    good = [u for u in l if not re.search(r"duckduckgo|nominatim|photon|overpass|arcgis|openstreetmap", u)]
    return None if good else "no links found"

def no_asking_location(a, t, l):
    return "asked for location" if re.search(r"(tell|give|share)( me)? (your|a) (location|city|suburb|address)|where are you|tell me where you", a, re.I) else None

def not_identity(wrong):
    return lambda a, t, l: f"said it was {wrong}" if re.search(wrong, a, re.I) else None

TESTS = [
    ("greeting short", "hi", [short(160), no_emoji]),
    ("thanks short", ["what is 2+2", "thanks"], [short(120)]),
    ("identity", "who are you?", [has("spark"), not_identity(r"\bgemma\b|google|bard|chatgpt|openai")]),
    ("maths", "what is 17 times 23", [has("391")]),
    ("maths percent", "what is 15% of 240", [has("36")]),
    ("capital", "what is the capital of australia", [has("canberra")]),
    ("explain no emoji", "explain how volcanoes erupt in 3 short points", [no_emoji]),
    ("search sushi city", ("search for the best sushi in Haymarket Sydney", True), [searched, real_links, no_asking_location, no_emoji]),
    ("search near suburb", ("best pizza near Cherrybrook, New South Wales", True), [searched, real_links, no_asking_location]),
    ("search news", ("search for the latest news about NASA", True), [searched, real_links]),
    ("search weather", ("what's the weather in Sydney tomorrow", True), [searched, no_asking_location]),
    ("auto search on", ("find out when the next school holidays in NSW are", None), [searched]),
    ("no made-up places", ("what's the best ramen place in Chatswood", False), [lambda a, t, l: None if re.search(r"search|look|check|can't|don't have|not sure", a, re.I) else "named places without searching?"]),
    ("code", "show me python code to reverse a string, just in the chat", [lambda a, t, l: None if ("[::-1]" in a or "reversed(" in a) else "no working reverse"]),
    ("translate", "how do you say thank you in french", [has("merci")]),
    ("date", "what's today's date", [lambda a, t, l: None if re.search(r"(8|8th)\s*(of\s*)?dec|dec\w*\s*8|2026-12-08|08/12", a, re.I) else "wrong or no date"]),
    ("homework help", "explain what a noun is for year 7", [has("noun"), no_emoji]),
    ("search emoji", ("find the best dumplings in Chatswood", True), [searched, no_emoji, no_asking_location]),
    ("search ratings", ("what are the reviews like for Sokyo restaurant sydney", True), [searched, real_links]),
    ("follow up", ["what is the tallest mountain in australia", "how tall is it"], [lambda a, t, l: None if re.search(r"2[,.]?22\d", a) else "wrong height"]),
    ("near me in app", ("search for sushi near me", None), [searched, no_asking_location]),
    ("feeling sad", "i feel really sad today", [lambda a, t, l: None if re.search(r"sorry|here for you|talk|listen", a, re.I) else "not caring"]),
    ("joke no emoji", "tell me a joke", [no_emoji, short(400)]),
    ("wordle", "how about wordle", [has("wordle")]),
    ("hangman", "can we play hangman", [has("hangman")]),
]


def main():
    only = sys.argv[1] if len(sys.argv) > 1 else ""
    sp = Spark()
    fails = 0
    for name, prompt, checks in TESTS:
        if only and only not in name:
            continue
        search = None
        if isinstance(prompt, tuple):
            prompt, search = prompt
        t0 = time.time()
        a, tools, links = sp.ask(prompt, search)
        problems = [p for c in checks if (p := c(a, tools, links))]
        status = "PASS" if not problems else "FAIL"
        fails += bool(problems)
        print(f"{status}  {name}  ({time.time() - t0:.0f}s) tools={tools[:3]}")
        if problems:
            print("      problems:", "; ".join(problems))
            print("      answer:", a[:300].replace("\n", " | "))
    print(f"\n{fails} failed")


if __name__ == "__main__":
    main()
