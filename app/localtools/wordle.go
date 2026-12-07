package localtools

// Wordle, run by Ollama itself: small models can't keep a word secret or check letters
// reliably, so the game lives here. "play wordle" starts a game in that chat, a 5-letter
// word is a guess, "give up" reveals the word. The model only gets the exact result to show.

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"
)

var wordleWords = strings.Fields(`
about above actor acute admit adopt adult after again agent agree ahead alarm album alert alike alive allow alone along
alter among anger angle angry apart apple apply arena argue arise array aside asset audio avoid award aware awful
bacon badge baker basic beach beard beast begin being below bench berry birth black blade blame blank blast blaze
bleed blend bless blind block blood bloom board boast bonus boost booth brain brand brave bread break brick bride
brief bring broad brown brush build bunch burst buyer cabin cable camel candy carry catch cause chain chair chalk
charm chart chase cheap check cheek cheer chess chest chief child chill choir civic claim class clean clear clerk
click cliff climb clock close cloud coach coast colour comic coral couch count court cover craft crane crash crazy
cream crime crisp cross crowd crown crush curve cycle daily dance dealt death debut delay depth diary dirty dizzy
doubt dough draft drain drama dream dress drink drive eager early earth eight elbow elder empty enjoy enter entry
equal error event every exact exist extra faith false fancy feast fence fever field fifth fifty fight final flame
flash fleet float flock flood floor flour fluid flute focus force forge forum found frame fresh front frost fruit
funny ghost giant given glass globe glove grace grade grain grand grant grape grass great green greet grief group
guard guess guest guide habit happy heart heavy hello honey horse hotel house human humor ideal image index inner
input issue jelly jewel joint judge juice knife knock label large laser later laugh layer learn lemon level light
limit lucky lunch magic major maker march match maybe mayor medal metal meter might minor model money month moral
motor mount mouse mouth movie music nerve never night noble noise north novel nurse ocean offer often olive onion
opera orbit order other outer owner paint panel paper party pasta patch peace pearl pedal phase phone photo piano
piece pilot pitch pizza place plain plane plant plate point polar pound power press price pride prime print prize
proof proud pupil puppy queen quick quiet quilt quote radio raise ranch range rapid reach ready realm relax reply
rider ridge right river robin robot rocky roast round route royal rugby ruler salad sauce scale scare scarf scene
scent score scout sense serve seven shade shake shape share shark sharp sheep shelf shell shine shirt shock shore
short shout sight silly since skill skirt sleep slice slide slope smart smell smile smoke snack snake solar solid
solve sound south space spare spark speak speed spell spend spice spoon sport spray squad stack staff stage stair
stamp stand stare start steam steel stick still stock stone storm story stove strip stuck study style sugar sunny
super swamp sweet swift swing sword table taste teach teeth thank theme thick thing think third throw thumb tiger
title toast today tooth topic torch total touch tough tower track trade train treat trend trial tribe trick truck
trust truth tulip twist uncle under unity until upper upset urban usual valid value video vivid voice waste watch
water wheat wheel where while whale white whole world worry worth wrist write wrong yacht young youth zebra`)

func init() { // keep only real 5-letter words
	keep := wordleWords[:0]
	for _, w := range wordleWords {
		if len(w) == 5 {
			keep = append(keep, w)
		}
	}
	wordleWords = keep
}

type wordleGame struct {
	answer  string
	guesses []string
	over    bool
}

var (
	wordleMu    sync.Mutex
	wordleGames = map[string]*wordleGame{} // chat id → game
)

var (
	startWordle = regexp.MustCompile(`(?i)\b(play|start|new|another|lets?|let's|how about|what about|can we|could we|wanna|want to|i want|do|try|game of|round of)\b[^.?!]{0,20}\bwordle\b|^\s*wordle\s*[!.?]*\s*$`)
	giveUp      = regexp.MustCompile(`(?i)\b(give up|i give up|reveal|tell me the word|what was the word|quit|stop)\b`)
	guessRe     = regexp.MustCompile(`^\s*([a-zA-Z]{5})\s*[!.?]*\s*$`)
)

// score: g = right letter right place, y = in the word elsewhere, b = not in the word
// (handles repeated letters the way Wordle does)
func scoreGuess(guess, answer string) string {
	res := []byte("bbbbb")
	left := map[byte]int{}
	for i := 0; i < 5; i++ {
		if guess[i] == answer[i] {
			res[i] = 'g'
		} else {
			left[answer[i]]++
		}
	}
	for i := 0; i < 5; i++ {
		if res[i] != 'g' && left[guess[i]] > 0 {
			res[i] = 'y'
			left[guess[i]]--
		}
	}
	return string(res)
}

func (g *wordleGame) board() string {
	var b strings.Builder
	b.WriteString("```wordle\n")
	for _, w := range g.guesses {
		fmt.Fprintf(&b, "%s %s\n", strings.ToUpper(w), scoreGuess(w, g.answer))
	}
	b.WriteString("```")
	return b.String()
}

func dots(guess, pattern string) string {
	name := map[byte]string{'g': "green (right spot)", 'y': "yellow (in the word, wrong spot)", 'b': "grey (not in the word)"}
	var b strings.Builder
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&b, "- %c: %s\n", guess[i]-32, name[pattern[i]])
	}
	return b.String()
}

func randN(n int) int {
	r, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
	return int(r.Int64())
}

func pick() string { return wordleWords[randN(len(wordleWords))] }

// Wordle handles a message in a chat. It returns the finished reply to show (Ollama answers
// Wordle moves itself, without the model), or "" when the message isn't a Wordle move.
func Wordle(chatID, message string) string {
	wordleMu.Lock()
	defer wordleMu.Unlock()
	g := wordleGames[chatID]
	if startWordle.MatchString(message) {
		stopAllGames(chatID) // one game at a time
		wordleGames[chatID] = &wordleGame{answer: pick()}
		return "Let's play **Wordle**! I've picked a secret 5-letter word.\n\n" +
			"- Type any 5-letter word to guess\n- **green**: right letter, right spot\n- **yellow**: in the word, wrong spot\n- **grey**: not in the word\n\nYou have **6 tries**. Say *give up* any time to see the word."
	}
	if g == nil || g.over {
		return ""
	}
	if giveUp.MatchString(message) {
		g.over = true
		return fmt.Sprintf("No worries! The word was **%s**. Say *play wordle* for a new one.", strings.ToUpper(g.answer))
	}
	m := guessRe.FindStringSubmatch(message)
	if m == nil {
		return "" // talking about something else: leave it to the model
	}
	guess := strings.ToLower(m[1])
	g.guesses = append(g.guesses, guess)
	pattern := scoreGuess(guess, g.answer)
	turn := len(g.guesses)
	out := g.board() + "\n\n" + dots(guess, pattern) + "\n"
	switch {
	case pattern == "ggggg":
		g.over = true
		out += fmt.Sprintf("**You got it in %d/6!** The word was **%s**. Say *play wordle* to go again.", turn, strings.ToUpper(g.answer))
	case turn >= 6:
		g.over = true
		out += fmt.Sprintf("That was your last try. The word was **%s**. Say *play wordle* to try another.", strings.ToUpper(g.answer))
	default:
		out += fmt.Sprintf("**%d of 6** tries used. What's your next guess?", turn)
	}
	return out
}
