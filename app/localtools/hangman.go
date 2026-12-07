package localtools

// Hangman, run by Ollama itself like Wordle: "play hangman" starts, a single letter or the
// whole word is a guess, "give up" reveals it. 6 wrong guesses and the drawing is finished.

import (
	"fmt"
	"regexp"
	"strings"
)

var hangmanExtra = strings.Fields(`animal balloon birthday blanket bridge butterfly camera candle castle chicken chocolate
computer cookie crayon desert dinosaur doctor dolphin dragon elephant engine farmer feather forest garden giraffe
guitar hamster helmet island jacket jungle kangaroo kitchen ladder library lizard magnet market monkey mountain
octopus orange parrot pencil penguin pirate planet pocket pumpkin puzzle rabbit rainbow rocket sandwich school
scissors shadow snowman soccer spider squirrel station student summer sunflower teacher tennis thunder tomato
treasure trumpet turtle umbrella unicorn vacation volcano wallet window winter wizard yellow`)

type hangmanGame struct {
	answer string
	tried  map[byte]bool
	wrong  []byte
	over   bool
}

var hangmanGames = map[string]*hangmanGame{}

var (
	startHangman = regexp.MustCompile(`(?i)\b(play|start|new|another|lets?|let's|how about|what about|can we|could we|wanna|want to|i want|do|try|game of|round of)\b[^.?!]{0,20}\bhang ?man\b|^\s*hang ?man\s*[!.?]*\s*$`)
	letterRe     = regexp.MustCompile(`^\s*([a-zA-Z])\s*[!.?]*\s*$`)
	wordGuessRe  = regexp.MustCompile(`^\s*(?:is it\s+)?([a-zA-Z]{2,15})\s*[!.?]*\s*$`)
)

var gallows = []string{
	"  +---+\n  |   |\n      |\n      |\n      |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n      |\n      |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n  |   |\n      |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n /|   |\n      |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n /|\\  |\n      |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n /|\\  |\n /    |\n      |\n=========",
	"  +---+\n  |   |\n  O   |\n /|\\  |\n / \\  |\n      |\n=========",
}

func (g *hangmanGame) shown() string {
	var b strings.Builder
	for i := 0; i < len(g.answer); i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		if g.tried[g.answer[i]] || g.over {
			b.WriteByte(g.answer[i] - 32)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (g *hangmanGame) solved() bool {
	for i := 0; i < len(g.answer); i++ {
		if !g.tried[g.answer[i]] {
			return false
		}
	}
	return true
}

func (g *hangmanGame) board(line string) string {
	wrong := "none yet"
	if len(g.wrong) > 0 {
		var w []string
		for _, c := range g.wrong {
			if c == '?' {
				w = append(w, "(a wrong word)")
			} else {
				w = append(w, string(c-32))
			}
		}
		wrong = strings.Join(w, ", ")
	}
	return fmt.Sprintf("```\n%s\n```\n\n**Word:** `%s`  (%d letters)\n\n- Wrong letters: %s\n- Wrong guesses left: **%d**\n\n%s",
		gallows[len(g.wrong)], g.shown(), len(g.answer), wrong, 6-len(g.wrong), line)
}

// Hangman handles a message in a chat: the finished reply, or "" when it isn't a Hangman move.
func Hangman(chatID, message string) string {
	wordleMu.Lock()
	defer wordleMu.Unlock()
	g := hangmanGames[chatID]
	if startHangman.MatchString(message) {
		words := append(append([]string{}, wordleWords...), hangmanExtra...)
		g = &hangmanGame{answer: words[randN(len(words))], tried: map[byte]bool{}}
		stopAllGames(chatID) // one game at a time
		hangmanGames[chatID] = g
		return "Let's play **Hangman**! I've picked a secret word.\n\n- Type **one letter** to guess it\n- Or type the **whole word** if you think you know it\n- **6 wrong guesses** and the drawing is finished\n- Say *give up* any time\n\n" + g.board("Your first letter?")
	}
	if g == nil || g.over {
		return ""
	}
	if giveUp.MatchString(message) {
		g.over = true
		return fmt.Sprintf("No worries! The word was **%s**. Say *play hangman* for a new one.", strings.ToUpper(g.answer))
	}
	var line string
	if m := letterRe.FindStringSubmatch(message); m != nil {
		c := strings.ToLower(m[1])[0]
		switch {
		case g.tried[c]:
			line = fmt.Sprintf("You already tried **%c**. Pick another letter!", c-32)
		case strings.IndexByte(g.answer, c) >= 0:
			g.tried[c] = true
			line = fmt.Sprintf("Yes, **%c** is in the word!", c-32)
		default:
			g.tried[c] = true
			g.wrong = append(g.wrong, c)
			line = fmt.Sprintf("No **%c** in this word.", c-32)
		}
	} else if m := wordGuessRe.FindStringSubmatch(message); m != nil && len(m[1]) == len(g.answer) {
		w := strings.ToLower(m[1])
		if w == g.answer {
			for i := 0; i < len(w); i++ {
				g.tried[w[i]] = true
			}
		} else {
			g.wrong = append(g.wrong, '?')
			line = fmt.Sprintf("It's not **%s**.", strings.ToUpper(w))
		}
	} else {
		return "" // not a guess: leave it to the model
	}
	switch {
	case g.solved():
		g.over = true
		return g.board(fmt.Sprintf("**You got it!** The word was **%s** (%d wrong guesses). Say *play hangman* to go again.", strings.ToUpper(g.answer), len(g.wrong)))
	case len(g.wrong) >= 6:
		g.over = true
		return g.board(fmt.Sprintf("Out of guesses! The word was **%s**. Say *play hangman* to try another.", strings.ToUpper(g.answer)))
	}
	return g.board(line + " Next letter?")
}
