package localtools

// Word search, made by Ollama itself so every word is really in the grid:
//   "make a word search"                       → random topic
//   "word search about animals"                → that topic
//   "word search with trumpet, coco, minecraft" → your own words
//   "show answers" / "give up"                 → where each word is

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var wsTopics = map[string][]string{
	"animals": strings.Fields("tiger zebra panda koala eagle shark whale horse rabbit monkey parrot turtle snake camel otter"),
	"space":   strings.Fields("planet comet orbit rocket galaxy moon star mars venus saturn meteor nebula astronaut sun"),
	"food":    strings.Fields("pizza pasta bread apple mango cheese burger salad noodle cookie banana sushi taco carrot"),
	"sport":   strings.Fields("soccer tennis rugby cricket hockey golf swim netball basketball goal coach team score race"),
	"school":  strings.Fields("pencil ruler eraser teacher maths science english library lunch recess homework desk book exam"),
	"music":   strings.Fields("trumpet guitar piano drums violin flute melody rhythm chord band song note tempo choir"),
	"ocean":   strings.Fields("coral wave reef tide shell crab dolphin octopus seaweed beach sand island anchor whale"),
	"weather": strings.Fields("rain cloud storm thunder sunny windy snow frost rainbow cyclone drizzle hail fog heat"),
}

type wsPlaced struct {
	word     string
	row, col int
	dr, dc   int
}

type wsGame struct {
	grid   [][]byte
	placed []wsPlaced
	topic  string
	over   bool
}

var wsGames = map[string]*wsGame{}

var (
	startWS   = regexp.MustCompile(`(?i)\bword ?search\b|\bwordsearch\b`)
	wsAbout   = regexp.MustCompile(`(?i)\b(?:about|on|of|for|with the theme|theme)\s+([a-z]+)`)
	wsWith    = regexp.MustCompile(`(?i)\b(?:with|using|containing)\s+(?:the\s+)?(?:words?:?\s+)?([a-z ,'-]+(?:,|\band\b)[a-z ,'-]+)`)
	wsAnswers = regexp.MustCompile(`(?i)\b(show|give|tell)\b[^.?!]{0,20}\b(answers?|solution|where)\b|\bgive up\b|\bi give up\b|\breveal\b`)
	wsLetters = regexp.MustCompile(`[^a-z]`)
)

var wsDirs = [][2]int{{0, 1}, {1, 0}, {1, 1}, {-1, 1}, {0, -1}, {1, -1}} // across, down, diagonals, backwards

func makeWordSearch(words []string, size int) *wsGame {
	for attempt := 0; attempt < 30; attempt++ {
		g := &wsGame{grid: make([][]byte, size)}
		for i := range g.grid {
			g.grid[i] = make([]byte, size)
		}
		ok := true
		// longest first: easier to fit
		ws := append([]string(nil), words...)
		sort.Slice(ws, func(i, j int) bool { return len(ws[i]) > len(ws[j]) })
		for _, w := range ws {
			placed := false
			for try := 0; try < 300 && !placed; try++ {
				d := wsDirs[randN(len(wsDirs))]
				r, c := randN(size), randN(size)
				er, ec := r+d[0]*(len(w)-1), c+d[1]*(len(w)-1)
				if er < 0 || er >= size || ec < 0 || ec >= size {
					continue
				}
				fits := true
				for i := 0; i < len(w); i++ {
					cell := g.grid[r+d[0]*i][c+d[1]*i]
					if cell != 0 && cell != w[i] {
						fits = false
						break
					}
				}
				if !fits {
					continue
				}
				for i := 0; i < len(w); i++ {
					g.grid[r+d[0]*i][c+d[1]*i] = w[i]
				}
				g.placed = append(g.placed, wsPlaced{w, r, c, d[0], d[1]})
				placed = true
			}
			if !placed {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for i := range g.grid {
			for j := range g.grid[i] {
				if g.grid[i][j] == 0 {
					g.grid[i][j] = byte('a' + randN(26))
				}
			}
		}
		return g
	}
	return nil
}

// the grid as a ```wordsearch block: the rows, then "---", then the words to find.
// The chat draws it as a puzzle you can play by clicking and dragging.
func (g *wsGame) gridText(words []string) string {
	var b strings.Builder
	b.WriteString("```wordsearch\n")
	for _, row := range g.grid {
		b.WriteString(strings.ToUpper(string(row)) + "\n")
	}
	b.WriteString("---\n")
	for _, w := range words {
		b.WriteString(strings.ToUpper(w) + "\n")
	}
	b.WriteString("```")
	return b.String()
}

func dirName(dr, dc int) string {
	switch [2]int{dr, dc} {
	case [2]int{0, 1}:
		return "across →"
	case [2]int{0, -1}:
		return "backwards ←"
	case [2]int{1, 0}:
		return "down ↓"
	case [2]int{1, 1}:
		return "diagonal ↘"
	case [2]int{-1, 1}:
		return "diagonal ↗"
	case [2]int{1, -1}:
		return "diagonal ↙"
	}
	return ""
}

// WordSearch handles a message: the finished reply, or "" when it isn't about a word search.
func WordSearch(chatID, message string) string {
	wordleMu.Lock()
	defer wordleMu.Unlock()
	g := wsGames[chatID]
	if g != nil && !g.over && wsAnswers.MatchString(message) {
		g.over = true
		var b strings.Builder
		b.WriteString("Here's where every word is (row 1 is the top, column 1 is the left):\n\n")
		for _, p := range g.placed {
			fmt.Fprintf(&b, "- **%s**: starts at row %d, column %d, going %s\n", strings.ToUpper(p.word), p.row+1, p.col+1, dirName(p.dr, p.dc))
		}
		b.WriteString("\nSay *make a word search* for a new one.")
		return b.String()
	}
	if !startWS.MatchString(message) {
		return ""
	}
	// your own words, a topic, or a random topic
	var words []string
	topic := ""
	if m := wsWith.FindStringSubmatch(message); m != nil {
		for _, w := range regexp.MustCompile(`\s*(?:,|\band\b)\s*`).Split(strings.ToLower(m[1]), -1) {
			w = wsLetters.ReplaceAllString(w, "")
			if len(w) >= 3 && len(w) <= 12 {
				words = append(words, w)
			}
		}
		topic = "your words"
	}
	if len(words) == 0 {
		if m := wsAbout.FindStringSubmatch(message); m != nil {
			t := strings.ToLower(m[1])
			for k := range wsTopics {
				if strings.HasPrefix(t, strings.TrimSuffix(k, "s")) {
					topic = k
				}
			}
		}
		if topic == "" {
			keys := make([]string, 0, len(wsTopics))
			for k := range wsTopics {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			topic = keys[randN(len(keys))]
		}
		pool := append([]string(nil), wsTopics[topic]...)
		for len(words) < 8 && len(pool) > 0 { // 8 random words from the topic
			i := randN(len(pool))
			if len(pool[i]) <= 11 {
				words = append(words, pool[i])
			}
			pool = append(pool[:i], pool[i+1:]...)
		}
	}
	if len(words) > 15 {
		words = words[:15]
	}
	longest := 0
	for _, w := range words {
		if len(w) > longest {
			longest = len(w)
		}
	}
	size := 12
	if longest > size {
		size = longest
	}
	g = makeWordSearch(words, size)
	if g == nil {
		return "Those words wouldn't all fit in one grid. Try fewer or shorter words!"
	}
	g.topic = topic
	wsGames[chatID] = g
	sort.Strings(words)
	return fmt.Sprintf("Here's your **word search** (%s)! Hover over the letters, click the first letter of a word and move to its last letter (across, down, diagonal or backwards), then click again. Found words get crossed off.\n\n%s\n\nSay *show answers* if you get stuck.",
		topic, g.gridText(words))
}
