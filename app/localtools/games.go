package localtools

// More games, run by Spark AI itself (like Wordle and Hangman) so they're always fair:
//   - Tic-tac-toe:       "play tic tac toe"        → type 1-9 to place your X
//   - Guess the number:  "guess the number"        → I pick 1-100, you guess
//   - Word scramble:     "word scramble"           → unscramble the letters
//   - Rock paper scissors: "rock paper scissors"   → best of 5
//   - Trivia:            "play trivia"             → 5 questions, answer A-D
// "give up" / "stop" ends any of them. One game per chat at a time.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type moreGame struct {
	kind string

	// tic-tac-toe
	board [9]byte

	// number
	secret, tries int

	// scramble
	word, shown string
	round, score int

	// rps
	you, me int

	// trivia
	order []int
	q     int

	// connect four, maths quiz, code breaker, riddles (games2.go)
	g2 *game2
}

var moreGames = map[string]*moreGame{}

var (
	startTTT      = regexp.MustCompile(`(?i)\b(tic[\s-]?tac[\s-]?toe|noughts and crosses|naughts and crosses)\b`)
	startNumber   = regexp.MustCompile(`(?i)\bguess (the|a|my)? ?number\b|\bnumber guess(ing)?\b`)
	startScramble = regexp.MustCompile(`(?i)\b(word )?scramble\b|\bunscramble\b|\banagram game\b`)
	startRPS      = regexp.MustCompile(`(?i)\brock[\s,]+paper[\s,]+scissors?\b|\brps\b`)
	startTrivia   = regexp.MustCompile(`(?i)\b(play|start|new|another|lets?|let's|do)\b[^.?!]{0,20}\b(trivia|quiz)\b|^\s*(trivia|quiz)( time| game)?\s*[!.?]*\s*$`)
	stopGame      = regexp.MustCompile(`(?i)^\s*(give up|i give up|stop|quit|end( game)?|i'?m done)\s*[!.?]*\s*$`)
	numberRe      = regexp.MustCompile(`^\s*(\d{1,3})\s*[!.?]*\s*$`)
	wordOnlyRe    = regexp.MustCompile(`^\s*([a-zA-Z]{2,15})\s*[!.?]*\s*$`)
	choiceRe      = regexp.MustCompile(`(?i)^\s*\(?([abcd])\)?\s*[!.?]*\s*$`)
)

// stopAllGames ends every game in this chat (call with wordleMu held)
func stopAllGames(chatID string) {
	delete(wordleGames, chatID)
	delete(hangmanGames, chatID)
	delete(moreGames, chatID)
}

// MoreGames handles a message: the finished reply, or "" when it isn't one of these games.
func MoreGames(chatID, message string) string {
	wordleMu.Lock()
	defer wordleMu.Unlock()

	// connect four, maths quiz, code breaker, riddles (checked first: "maths quiz" isn't trivia)
	if out := startMore2(chatID, message); out != "" {
		return out
	}
	switch {
	case startTTT.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "ttt"}
		for i := range g.board {
			g.board[i] = '.'
		}
		moreGames[chatID] = g
		return "Let's play **Tic-tac-toe**! You're **X** and you go first. Type a number from **1 to 9** to pick a square.\n\n" + g.tttBoard()
	case startNumber.MatchString(message):
		stopAllGames(chatID)
		moreGames[chatID] = &moreGame{kind: "number", secret: 1 + randN(100)}
		return "Let's play **Guess the number**! I'm thinking of a number from **1 to 100**. Type a guess and I'll tell you if it's higher or lower."
	case startScramble.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "scramble"}
		moreGames[chatID] = g
		g.newScramble()
		return "Let's play **Word scramble**! 5 words. Unscramble the letters and type the word. Say *skip* to move on.\n\n" + g.scrambleLine()
	case startRPS.MatchString(message) && !rpsMove(message, nil):
		stopAllGames(chatID)
		moreGames[chatID] = &moreGame{kind: "rps"}
		return "Let's play **Rock, paper, scissors**, best of 5! Type **rock**, **paper** or **scissors**."
	case startTrivia.MatchString(message):
		stopAllGames(chatID)
		g := &moreGame{kind: "trivia"}
		g.order = shuffled(len(triviaBank))[:5]
		moreGames[chatID] = g
		return "Let's play **Trivia**! 5 questions. Answer with **A**, **B**, **C** or **D**.\n\n" + g.question()
	}

	g := moreGames[chatID]
	if g == nil {
		return ""
	}
	if stopGame.MatchString(message) {
		delete(moreGames, chatID)
		switch g.kind {
		case "number":
			return fmt.Sprintf("No worries! The number was **%d**.", g.secret)
		case "scramble":
			return fmt.Sprintf("No worries! The word was **%s**. You got %d right.", strings.ToUpper(g.word), g.score)
		case "code":
			c := g.g2.code
			return fmt.Sprintf("No worries! The code was **%d%d%d%d**.", c[0], c[1], c[2], c[3])
		case "riddle":
			return g.g2.riddleGiveUp()
		case "maths":
			return fmt.Sprintf("Quiz over! You got **%d** right.", g.score)
		}
		return "Game over. Say the game's name to play again!"
	}
	switch g.kind {
	case "ttt":
		return g.tttMove(chatID, message)
	case "number":
		return g.numberMove(chatID, message)
	case "scramble":
		return g.scrambleMove(chatID, message)
	case "rps":
		return g.rpsRound(chatID, message)
	case "trivia":
		return g.triviaMove(chatID, message)
	}
	return g.play2(chatID, message)
}

func shuffled(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := randN(i + 1)
		p[i], p[j] = p[j], p[i]
	}
	return p
}

// ---- tic-tac-toe --------------------------------------------------------------------------

var tttLines = [8][3]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 8}, {0, 3, 6}, {1, 4, 7}, {2, 5, 8}, {0, 4, 8}, {2, 4, 6}}

// the board as a ```tictactoe block (9 characters: X, O or .), drawn as a grid by the chat
func (g *moreGame) tttBoard() string { return "```tictactoe\n" + string(g.board[:]) + "\n```" }

func tttWinner(b [9]byte) byte {
	for _, l := range tttLines {
		if b[l[0]] != '.' && b[l[0]] == b[l[1]] && b[l[1]] == b[l[2]] {
			return b[l[0]]
		}
	}
	for _, c := range b {
		if c == '.' {
			return 0
		}
	}
	return '='
}

// minimax: the computer's best square (it never loses, but sometimes picks a random good move)
func tttBest(b [9]byte) int {
	var score func(b [9]byte, turn byte) int
	score = func(b [9]byte, turn byte) int {
		switch tttWinner(b) {
		case 'O':
			return 1
		case 'X':
			return -1
		case '=':
			return 0
		}
		best := -2
		if turn == 'X' {
			best = 2
		}
		for i := range b {
			if b[i] != '.' {
				continue
			}
			b[i] = turn
			next := byte('X')
			if turn == 'X' {
				next = 'O'
			}
			s := score(b, next)
			b[i] = '.'
			if (turn == 'O' && s > best) || (turn == 'X' && s < best) {
				best = s
			}
		}
		return best
	}
	var good []int
	top := -2
	for i := range b {
		if b[i] != '.' {
			continue
		}
		b[i] = 'O'
		s := score(b, 'X')
		b[i] = '.'
		if s > top {
			top, good = s, []int{i}
		} else if s == top {
			good = append(good, i)
		}
	}
	return good[randN(len(good))]
}

func (g *moreGame) tttMove(chatID, message string) string {
	m := numberRe.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[1])
	if n < 1 || n > 9 {
		return "Pick a square from **1 to 9**.\n\n" + g.tttBoard()
	}
	if g.board[n-1] != '.' {
		return fmt.Sprintf("Square **%d** is taken. Pick another!\n\n%s", n, g.tttBoard())
	}
	g.board[n-1] = 'X'
	if w := tttWinner(g.board); w != 0 {
		return g.tttEnd(chatID, w)
	}
	o := tttBest(g.board)
	g.board[o] = 'O'
	if w := tttWinner(g.board); w != 0 {
		return g.tttEnd(chatID, w)
	}
	return fmt.Sprintf("I put my **O** on square **%d**. Your turn!\n\n%s", o+1, g.tttBoard())
}

func (g *moreGame) tttEnd(chatID string, w byte) string {
	delete(moreGames, chatID)
	line := map[byte]string{'X': "**You win!** Nice one.", 'O': "**I win!** Better luck next time.", '=': "**It's a draw!**"}[w]
	return g.tttBoard() + "\n\n" + line + " Say *tic tac toe* to play again."
}

// ---- guess the number ---------------------------------------------------------------------

func (g *moreGame) numberMove(chatID, message string) string {
	m := numberRe.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[1])
	g.tries++
	switch {
	case n == g.secret:
		delete(moreGames, chatID)
		return fmt.Sprintf("**Yes! It was %d.** You got it in **%d** tries. Say *guess the number* to go again.", n, g.tries)
	case n < g.secret:
		return fmt.Sprintf("**%d** is too low. Go **higher**! (try %d)", n, g.tries)
	default:
		return fmt.Sprintf("**%d** is too high. Go **lower**! (try %d)", n, g.tries)
	}
}

// ---- word scramble ------------------------------------------------------------------------

func (g *moreGame) newScramble() {
	words := append(append([]string{}, wordleWords...), hangmanExtra...)
	g.word = words[randN(len(words))]
	g.round++
	b := []byte(g.word)
	for tries := 0; tries < 10 && string(b) == g.word; tries++ {
		for i := len(b) - 1; i > 0; i-- {
			j := randN(i + 1)
			b[i], b[j] = b[j], b[i]
		}
	}
	g.shown = strings.ToUpper(strings.Join(strings.Split(string(b), ""), " "))
}

func (g *moreGame) scrambleLine() string {
	return fmt.Sprintf("**Word %d of 5:** `%s` (%d letters)", g.round, g.shown, len(g.word))
}

func (g *moreGame) scrambleMove(chatID, message string) string {
	skip := regexp.MustCompile(`(?i)^\s*(skip|pass|next)\s*[!.?]*\s*$`).MatchString(message)
	m := wordOnlyRe.FindStringSubmatch(message)
	if !skip && m == nil {
		return ""
	}
	var line string
	switch {
	case skip:
		line = fmt.Sprintf("Skipped! It was **%s**.", strings.ToUpper(g.word))
	case strings.EqualFold(m[1], g.word) || (sameLetters(m[1], g.word) && IsWord(m[1])):
		g.score++
		line = fmt.Sprintf("**Correct!** It was **%s**.", strings.ToUpper(g.word))
	default:
		return fmt.Sprintf("Not quite. Try again, or say *skip*.\n\n%s", g.scrambleLine())
	}
	if g.round >= 5 {
		delete(moreGames, chatID)
		return fmt.Sprintf("%s\n\n**Game over!** You got **%d of 5**. Say *word scramble* to play again.", line, g.score)
	}
	g.newScramble()
	return line + "\n\n" + g.scrambleLine()
}

func sameLetters(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if len(a) != len(b) {
		return false
	}
	n := map[rune]int{}
	for _, c := range a {
		n[c]++
	}
	for _, c := range b {
		n[c]--
	}
	for _, v := range n {
		if v != 0 {
			return false
		}
	}
	return true
}

// ---- rock paper scissors ------------------------------------------------------------------

var rpsNames = []string{"rock", "paper", "scissors"}

// rpsMove reads a single move ("rock", "paper", "scissors"/"scissor"); sets *out if given
func rpsMove(message string, out *int) bool {
	m := strings.ToLower(strings.Trim(strings.TrimSpace(message), "!.?"))
	for i, n := range rpsNames {
		if m == n || (n == "scissors" && m == "scissor") {
			if out != nil {
				*out = i
			}
			return true
		}
	}
	return false
}

func (g *moreGame) rpsRound(chatID, message string) string {
	var you int
	if !rpsMove(message, &you) {
		return ""
	}
	me := randN(3)
	var line string
	switch (you - me + 3) % 3 {
	case 0:
		line = "It's a **tie**!"
	case 1:
		g.you++
		line = fmt.Sprintf("**%s** beats %s. **You win this round!**", strings.Title(rpsNames[you]), rpsNames[me])
	default:
		g.me++
		line = fmt.Sprintf("**%s** beats %s. **I win this round!**", strings.Title(rpsNames[me]), rpsNames[you])
	}
	out := fmt.Sprintf("You: **%s** · Me: **%s**\n\n%s\n\n**Score:** you %d, me %d", rpsNames[you], rpsNames[me], line, g.you, g.me)
	if g.you == 3 || g.me == 3 {
		delete(moreGames, chatID)
		if g.you == 3 {
			return out + "\n\n**You won the match!** Say *rock paper scissors* for a rematch."
		}
		return out + "\n\n**I won the match!** Say *rock paper scissors* for a rematch."
	}
	return out + "\n\nNext move?"
}

// ---- trivia -------------------------------------------------------------------------------

type triviaQ struct {
	q      string
	opts   [4]string
	answer int // 0-3
}

var triviaBank = []triviaQ{
	{"What is the capital of Australia?", [4]string{"Sydney", "Melbourne", "Canberra", "Perth"}, 2},
	{"How many planets are in our solar system?", [4]string{"7", "8", "9", "10"}, 1},
	{"What gas do plants take in from the air?", [4]string{"Oxygen", "Nitrogen", "Carbon dioxide", "Helium"}, 2},
	{"Which is the largest ocean?", [4]string{"Atlantic", "Indian", "Arctic", "Pacific"}, 3},
	{"What is 12 × 12?", [4]string{"124", "144", "132", "156"}, 1},
	{"Which animal is the tallest?", [4]string{"Elephant", "Giraffe", "Camel", "Horse"}, 1},
	{"What is the hardest natural substance?", [4]string{"Gold", "Iron", "Diamond", "Quartz"}, 2},
	{"Who painted the Mona Lisa?", [4]string{"Leonardo da Vinci", "Picasso", "Van Gogh", "Michelangelo"}, 0},
	{"How many sides does a hexagon have?", [4]string{"5", "6", "7", "8"}, 1},
	{"What is the boiling point of water at sea level?", [4]string{"90°C", "100°C", "110°C", "120°C"}, 1},
	{"Which planet is known as the Red Planet?", [4]string{"Venus", "Jupiter", "Mars", "Mercury"}, 2},
	{"What is the largest mammal?", [4]string{"Elephant", "Blue whale", "Giraffe", "Hippo"}, 1},
	{"In which country are the pyramids of Giza?", [4]string{"Mexico", "Egypt", "Peru", "Greece"}, 1},
	{"How many bones are in the adult human body?", [4]string{"186", "206", "226", "256"}, 1},
	{"What is the chemical symbol for gold?", [4]string{"Go", "Gd", "Au", "Ag"}, 2},
	{"Which instrument has 88 keys?", [4]string{"Organ", "Piano", "Accordion", "Harp"}, 1},
	{"How many players are on a soccer team on the field?", [4]string{"9", "10", "11", "12"}, 2},
	{"What is the fastest land animal?", [4]string{"Lion", "Cheetah", "Horse", "Greyhound"}, 1},
	{"What is the longest river in the world?", [4]string{"Amazon", "Nile", "Yangtze", "Mississippi"}, 1},
	{"How many minutes are in 3 hours?", [4]string{"120", "150", "180", "200"}, 2},
	{"Which language has the most native speakers?", [4]string{"English", "Spanish", "Hindi", "Mandarin Chinese"}, 3},
	{"What do bees make?", [4]string{"Milk", "Honey", "Silk", "Wax paper"}, 1},
	{"What is the smallest prime number?", [4]string{"0", "1", "2", "3"}, 2},
	{"Which Australian animal lays eggs?", [4]string{"Kangaroo", "Koala", "Platypus", "Wombat"}, 2},
	{"What is the main language of Brazil?", [4]string{"Spanish", "Portuguese", "French", "English"}, 1},
	{"How many continents are there?", [4]string{"5", "6", "7", "8"}, 2},
	{"What is H2O?", [4]string{"Salt", "Water", "Oxygen", "Sugar"}, 1},
	{"Which brass instrument has three valves and is often the highest in a band?", [4]string{"Tuba", "Trombone", "Trumpet", "French horn"}, 2},
	{"What is the square root of 81?", [4]string{"7", "8", "9", "10"}, 2},
	{"Which planet has the biggest rings?", [4]string{"Saturn", "Uranus", "Neptune", "Earth"}, 0},
}

func (g *moreGame) question() string {
	t := triviaBank[g.order[g.q]]
	return fmt.Sprintf("**Question %d of 5:** %s\n\n- **A.** %s\n- **B.** %s\n- **C.** %s\n- **D.** %s",
		g.q+1, t.q, t.opts[0], t.opts[1], t.opts[2], t.opts[3])
}

func (g *moreGame) triviaMove(chatID, message string) string {
	m := choiceRe.FindStringSubmatch(message)
	if m == nil {
		return ""
	}
	pick := int(strings.ToLower(m[1])[0] - 'a')
	t := triviaBank[g.order[g.q]]
	var line string
	if pick == t.answer {
		g.score++
		line = fmt.Sprintf("**Correct!** It's **%s**.", t.opts[t.answer])
	} else {
		line = fmt.Sprintf("**Not quite.** The answer was **%c. %s**.", 'A'+t.answer, t.opts[t.answer])
	}
	g.q++
	if g.q >= 5 {
		delete(moreGames, chatID)
		return fmt.Sprintf("%s\n\n**Final score: %d of 5.** Say *play trivia* for new questions.", line, g.score)
	}
	return line + "\n\n" + g.question()
}
