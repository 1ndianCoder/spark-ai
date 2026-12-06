package localtools

// Even more games (same rules as games.go: run by Spark AI itself, one game per chat):
//   - Connect Four:  "play connect four"  → type a column 1-7 to drop your piece
//   - Maths quiz:    "maths quiz"         → 10 quick sums, answer with the number
//   - Code breaker:  "code breaker"       → guess my 4-digit code (digits 1-6), 10 tries
//   - Riddles:       "tell me a riddle"   → guess the answer, "hint" or "give up"

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	startC4     = regexp.MustCompile(`(?i)\bconnect ?(four|4)\b|\bfour in a row\b`)
	startMaths  = regexp.MustCompile(`(?i)\b(math|maths|mental maths?|times ?tables?|arithmetic)\s+(quiz|game|challenge|test)\b|\bquiz me on (math|maths|times ?tables)\b`)
	startCode   = regexp.MustCompile(`(?i)\b(code ?breaker|mastermind|crack the code|bulls and cows)\b`)
	startRiddle = regexp.MustCompile(`(?i)\b(tell|give|ask)\s+me\s+a\s+riddle\b|\b(play|start|another|next|new)\b[^.?!]{0,15}\briddles?\b|^\s*riddles?( time)?\s*[!.?]*\s*$`)
	intRe       = regexp.MustCompile(`^\s*(-?\d+)\s*[!.?]*\s*$`)
	codeRe      = regexp.MustCompile(`^\s*([1-6])\s*,?\s*([1-6])\s*,?\s*([1-6])\s*,?\s*([1-6])\s*[!.?]*\s*$`)
)

type game2 struct {
	// connect four: 6 rows × 7 columns, row 0 at the top
	grid [6][7]byte

	// maths
	a, b, ans int
	op        string

	// code breaker
	code    [4]int
	guesses []string

	// riddles
	riddle int
	hinted bool
}

// startMore2 starts one of these games, or returns "" (called by MoreGames with the lock held)
func startMore2(chatID, message string) string {
	switch {
	case startC4.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "c4", g2: &game2{}}
		for r := range g.g2.grid {
			for c := range g.g2.grid[r] {
				g.g2.grid[r][c] = '.'
			}
		}
		moreGames[chatID] = g
		return "Let's play **Connect Four**! You're **red**, I'm **yellow**. Get four in a row (across, down or diagonal). Type a column **1 to 7** to drop your piece.\n\n" + g.g2.c4Board()
	case startMaths.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "maths", g2: &game2{}}
		moreGames[chatID] = g
		g.g2.newSum(0)
		return "Let's do a **Maths quiz**! 10 questions, they get harder as you go. Type the answer as a number.\n\n" + g.g2.sumLine(g.round)
	case startCode.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "code", g2: &game2{}}
		for i := range g.g2.code {
			g.g2.code[i] = 1 + randN(6)
		}
		moreGames[chatID] = g
		return "Let's play **Code breaker**! I've picked a secret **4-digit code** using the digits **1 to 6** (digits can repeat). You have **10 tries**.\n\nAfter each guess I'll tell you:\n- **right spot**: right digit in the right place\n- **wrong spot**: right digit, but in a different place\n\nType 4 digits, like `1234`."
	case startRiddle.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "riddle", g2: &game2{riddle: randN(len(riddles))}}
		moreGames[chatID] = g
		return "Here's a **riddle**:\n\n> " + riddles[g.g2.riddle].q + "\n\nType your answer, or say *hint* or *give up*."
	}
	return ""
}

// play2: a move in one of these games ("" when the message isn't a move)
func (g *moreGame) play2(chatID, message string) string {
	switch g.kind {
	case "c4":
		return g.g2.c4Move(chatID, message)
	case "maths":
		return g.mathsMove(chatID, message)
	case "code":
		return g.g2.codeMove(chatID, message)
	case "riddle":
		return g.g2.riddleMove(chatID, message)
	}
	return ""
}

// ---- connect four -------------------------------------------------------------------------

// the board as a ```connect4 block: 6 lines of 7 characters (R, Y or .), top row first
func (g *game2) c4Board() string {
	var b strings.Builder
	b.WriteString("```connect4\n")
	for _, row := range g.grid {
		b.WriteString(string(row[:]) + "\n")
	}
	b.WriteString("```")
	return b.String()
}

func (g *game2) drop(col int, who byte) int {
	for r := 5; r >= 0; r-- {
		if g.grid[r][col] == '.' {
			g.grid[r][col] = who
			return r
		}
	}
	return -1
}

func (g *game2) undrop(col int) {
	for r := 0; r < 6; r++ {
		if g.grid[r][col] != '.' {
			g.grid[r][col] = '.'
			return
		}
	}
}

func (g *game2) c4Winner() byte {
	dirs := [][2]int{{0, 1}, {1, 0}, {1, 1}, {1, -1}}
	for r := 0; r < 6; r++ {
		for c := 0; c < 7; c++ {
			p := g.grid[r][c]
			if p == '.' {
				continue
			}
			for _, d := range dirs {
				n := 1
				for k := 1; k < 4; k++ {
					rr, cc := r+d[0]*k, c+d[1]*k
					if rr < 0 || rr >= 6 || cc < 0 || cc >= 7 || g.grid[rr][cc] != p {
						break
					}
					n++
				}
				if n == 4 {
					return p
				}
			}
		}
	}
	for c := 0; c < 7; c++ {
		if g.grid[0][c] == '.' {
			return 0
		}
	}
	return '='
}

// c4Score: how good the board looks for Y (a quick count of open lines)
func (g *game2) c4Score() int {
	score := 0
	dirs := [][2]int{{0, 1}, {1, 0}, {1, 1}, {1, -1}}
	for r := 0; r < 6; r++ {
		for c := 0; c < 7; c++ {
			for _, d := range dirs {
				y, red, ok := 0, 0, true
				for k := 0; k < 4; k++ {
					rr, cc := r+d[0]*k, c+d[1]*k
					if rr < 0 || rr >= 6 || cc < 0 || cc >= 7 {
						ok = false
						break
					}
					switch g.grid[rr][cc] {
					case 'Y':
						y++
					case 'R':
						red++
					}
				}
				if !ok || (y > 0 && red > 0) {
					continue
				}
				score += []int{0, 1, 4, 16, 1000}[y] - []int{0, 1, 5, 20, 1000}[red]
			}
		}
	}
	for r := 0; r < 6; r++ { // the middle column is worth more
		if g.grid[r][3] == 'Y' {
			score += 3
		}
	}
	return score
}

// c4AI: look 4 moves ahead (minimax with alpha-beta); a fair but tricky opponent
func (g *game2) c4AI() int {
	var search func(depth int, yellow bool, alpha, beta int) int
	search = func(depth int, yellow bool, alpha, beta int) int {
		switch g.c4Winner() {
		case 'Y':
			return 100000 + depth
		case 'R':
			return -100000 - depth
		case '=':
			return 0
		}
		if depth == 0 {
			return g.c4Score()
		}
		best := -1 << 30
		if !yellow {
			best = 1 << 30
		}
		for _, c := range []int{3, 2, 4, 1, 5, 0, 6} {
			if g.grid[0][c] != '.' {
				continue
			}
			who := byte('R')
			if yellow {
				who = 'Y'
			}
			g.drop(c, who)
			s := search(depth-1, !yellow, alpha, beta)
			g.undrop(c)
			if yellow {
				best = max(best, s)
				alpha = max(alpha, s)
			} else {
				best = min(best, s)
				beta = min(beta, s)
			}
			if alpha >= beta {
				break
			}
		}
		return best
	}
	bestCol, bestScore := -1, -1<<30
	for _, c := range []int{3, 2, 4, 1, 5, 0, 6} {
		if g.grid[0][c] != '.' {
			continue
		}
		g.drop(c, 'Y')
		s := search(4, false, -1<<30, 1<<30) + randN(3) // a little variety
		g.undrop(c)
		if s > bestScore {
			bestCol, bestScore = c, s
		}
	}
	return bestCol
}

func (g *game2) c4Move(chatID, message string) string {
	m := intRe.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	col, _ := strconv.Atoi(m[1])
	if col < 1 || col > 7 {
		return "Pick a column from **1 to 7**.\n\n" + g.c4Board()
	}
	if g.grid[0][col-1] != '.' {
		return fmt.Sprintf("Column **%d** is full. Pick another!\n\n%s", col, g.c4Board())
	}
	g.drop(col-1, 'R')
	if w := g.c4Winner(); w != 0 {
		return g.c4End(chatID, w)
	}
	ai := g.c4AI()
	g.drop(ai, 'Y')
	if w := g.c4Winner(); w != 0 {
		return g.c4End(chatID, w)
	}
	return fmt.Sprintf("I dropped mine in column **%d**. Your turn!\n\n%s", ai+1, g.c4Board())
}

func (g *game2) c4End(chatID string, w byte) string {
	delete(moreGames, chatID)
	line := map[byte]string{'R': "**You win!** Four in a row.", 'Y': "**I win!** Four in a row.", '=': "**It's a draw!** The board is full."}[w]
	return g.c4Board() + "\n\n" + line + " Say *connect four* to play again."
}

// ---- maths quiz ---------------------------------------------------------------------------

// newSum: a question that gets harder each round (round 0-9)
func (g *game2) newSum(round int) {
	switch {
	case round < 3:
		g.a, g.b = 2+randN(18), 2+randN(18)
		if randN(2) == 0 {
			g.op, g.ans = "+", g.a+g.b
		} else {
			if g.b > g.a {
				g.a, g.b = g.b, g.a
			}
			g.op, g.ans = "−", g.a-g.b
		}
	case round < 7:
		g.a, g.b = 2+randN(11), 2+randN(11)
		g.op, g.ans = "×", g.a*g.b
	default:
		g.b = 2 + randN(11)
		g.ans = 2 + randN(11)
		g.a = g.b * g.ans
		g.op = "÷"
	}
}

func (g *game2) sumLine(round int) string {
	return fmt.Sprintf("**Question %d of 10:** what is **%d %s %d**?", round+1, g.a, g.op, g.b)
}

func (g *moreGame) mathsMove(chatID, message string) string {
	m := intRe.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[1])
	var line string
	if n == g.g2.ans {
		g.score++
		line = "**Correct!**"
	} else {
		line = fmt.Sprintf("**Not quite.** %d %s %d = **%d**.", g.g2.a, g.g2.op, g.g2.b, g.g2.ans)
	}
	g.round++
	if g.round >= 10 {
		delete(moreGames, chatID)
		verdict := "Keep practising!"
		switch {
		case g.score == 10:
			verdict = "A perfect score!"
		case g.score >= 8:
			verdict = "Great work!"
		case g.score >= 5:
			verdict = "Nice effort!"
		}
		return fmt.Sprintf("%s\n\n**You got %d of 10.** %s Say *maths quiz* to go again.", line, g.score, verdict)
	}
	g.g2.newSum(g.round)
	return line + "\n\n" + g.g2.sumLine(g.round)
}

// ---- code breaker -------------------------------------------------------------------------

func (g *game2) codeMove(chatID, message string) string {
	m := codeRe.FindStringSubmatch(message)
	if m == nil {
		if regexp.MustCompile(`^\s*\d{1,8}\s*$`).MatchString(message) {
			return "Use **4 digits**, each from **1 to 6**, like `1234`."
		}
		return ""
	}
	var guess [4]int
	for i := 0; i < 4; i++ {
		guess[i], _ = strconv.Atoi(m[i+1])
	}
	right, wrong := 0, 0
	left := map[int]int{}
	for i := 0; i < 4; i++ {
		if guess[i] == g.code[i] {
			right++
		} else {
			left[g.code[i]]++
		}
	}
	for i := 0; i < 4; i++ {
		if guess[i] != g.code[i] && left[guess[i]] > 0 {
			wrong++
			left[guess[i]]--
		}
	}
	g.guesses = append(g.guesses, fmt.Sprintf("| %d | `%d %d %d %d` | %d | %d |", len(g.guesses)+1, guess[0], guess[1], guess[2], guess[3], right, wrong))
	table := "| Try | Guess | Right spot | Wrong spot |\n|---|---|---|---|\n" + strings.Join(g.guesses, "\n")
	code := fmt.Sprintf("%d%d%d%d", g.code[0], g.code[1], g.code[2], g.code[3])
	switch {
	case right == 4:
		delete(moreGames, chatID)
		return fmt.Sprintf("%s\n\n**You cracked it in %d tries!** The code was **%s**. Say *code breaker* to play again.", table, len(g.guesses), code)
	case len(g.guesses) >= 10:
		delete(moreGames, chatID)
		return fmt.Sprintf("%s\n\nOut of tries! The code was **%s**. Say *code breaker* to try again.", table, code)
	}
	return fmt.Sprintf("%s\n\n**%d tries left.** Next guess?", table, 10-len(g.guesses))
}

// ---- riddles ------------------------------------------------------------------------------

type riddleQ struct {
	q, hint string
	answers []string
}

var riddles = []riddleQ{
	{"What has keys but can't open locks?", "You might play music on it.", []string{"piano", "keyboard"}},
	{"What has to be broken before you can use it?", "You might have one for breakfast.", []string{"egg", "an egg"}},
	{"I'm tall when I'm young and short when I'm old. What am I?", "I give light.", []string{"candle", "a candle"}},
	{"What month of the year has 28 days?", "Think about every month.", []string{"all", "all of them", "every month", "all months"}},
	{"What is full of holes but still holds water?", "You use it to clean.", []string{"sponge", "a sponge"}},
	{"What question can you never answer yes to?", "You'd have to be awake to say it.", []string{"are you asleep", "are you asleep yet"}},
	{"What goes up but never comes down?", "Everyone has one, and it changes every birthday.", []string{"age", "your age"}},
	{"What gets wet while drying?", "You use it after a shower.", []string{"towel", "a towel"}},
	{"What can you catch, but not throw?", "Achoo!", []string{"cold", "a cold"}},
	{"What has one eye, but can't see?", "It's used for sewing.", []string{"needle", "a needle"}},
	{"What has many teeth, but can't bite?", "It goes through your hair.", []string{"comb", "a comb"}},
	{"What has a neck but no head?", "You drink from it.", []string{"bottle", "a bottle"}},
	{"The more of this there is, the less you see. What is it?", "Turn off the lights.", []string{"darkness", "the dark", "dark"}},
	{"What has hands but can't clap?", "It tells you something every second.", []string{"clock", "a clock", "watch"}},
	{"What can travel all around the world while staying in a corner?", "It goes on letters.", []string{"stamp", "a stamp"}},
	{"What has words, but never speaks?", "You're probably reading one at school.", []string{"book", "a book"}},
	{"What runs all around a backyard, yet never moves?", "It keeps the dog in.", []string{"fence", "a fence"}},
	{"What has legs, but doesn't walk?", "You eat dinner at it.", []string{"table", "a table", "chair"}},
	{"I have cities, but no houses. I have mountains, but no trees. I have water, but no fish. What am I?", "You'd use me to find your way.", []string{"map", "a map"}},
	{"What can you hold in your left hand but not in your right?", "It's attached to you.", []string{"your right hand", "right hand", "your right elbow", "right elbow"}},
	{"What kind of band never plays music?", "It holds things together.", []string{"rubber band", "a rubber band", "elastic band"}},
	{"What building has the most stories?", "It's full of books.", []string{"library", "the library", "a library"}},
}

func (g *game2) riddleMove(chatID, message string) string {
	r := riddles[g.riddle]
	if regexp.MustCompile(`(?i)^\s*(hint|clue|give me a (hint|clue))\s*[!.?]*\s*$`).MatchString(message) {
		g.hinted = true
		return "**Hint:** " + r.hint
	}
	guess := strings.ToLower(strings.Trim(strings.TrimSpace(message), "!.?"))
	guess = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(guess, "is it "), "it's "), "a ")
	if len(guess) > 40 {
		return "" // a long message: probably not an answer
	}
	for _, a := range r.answers {
		a = strings.TrimPrefix(a, "a ")
		if guess == a || strings.TrimPrefix(guess, "the ") == strings.TrimPrefix(a, "the ") || strings.HasSuffix(guess, " "+a) {
			delete(moreGames, chatID)
			return fmt.Sprintf("**Correct!** It's **%s**. Say *tell me a riddle* for another one.", r.answers[0])
		}
	}
	if !g.hinted {
		return "Not quite! Try again, or say *hint*."
	}
	return "Not quite! Try again, or say *give up*."
}

// riddleGiveUp: the answer, when "give up" ends a riddle
func (g *game2) riddleGiveUp() string {
	return fmt.Sprintf("The answer was **%s**. Say *tell me a riddle* for another one.", riddles[g.riddle].answers[0])
}
