package localtools

// Spark AI: always-on learning. No buttons: every finished answer from a local model is saved
// as a training example (on this Mac only). If your next message says it was wrong ("no",
// "that's wrong", "not what I asked"…), it's saved as a bad example instead. Every so often,
// when enough new examples have built up and the Mac is plugged in, training runs by itself.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	complaint = regexp.MustCompile(`(?i)^\s*(no+\b|nope|wrong|incorrect|that'?s (not|wrong|incorrect)|that is (not|wrong)|not what i|you'?re wrong|you are wrong|bad answer|that'?s bad|try again|redo|why did you|that doesn'?t|this doesn'?t|it doesn'?t work|doesn'?t work|you made (that|it) up|that'?s made up|stop)`)
	gameText  = regexp.MustCompile(`^\s*[a-zA-Z]{1}\s*$|^\s*[a-zA-Z]{5}\s*$|^\s*[1-9]\s*$|^\s*(rock|paper|scissors|hint|give up|answer)\s*[!.?]*\s*$`)
)

// AutoLearn looks at the last exchange (prompt → answer) and the user's reply to it.
func AutoLearn(prompt, answer, reply, model string) {
	prompt, answer = strings.TrimSpace(prompt), strings.TrimSpace(answer)
	if prompt == "" || answer == "" || len(answer) > 12000 || strings.HasSuffix(model, "cloud") {
		return
	}
	if isGame(prompt) || isGame(answer) {
		return
	}
	Rate(Rating{Prompt: prompt, Answer: answer, Good: !complaint.MatchString(reply), Model: "auto:" + model})
}

func isGame(s string) bool {
	if gameText.MatchString(s) {
		return true
	}
	for _, re := range []*regexp.Regexp{startWordle, startHangman, startWS, startTTT, startNumber, startScramble, startRPS, startTrivia, startC4, startMaths, startCode, startRiddle} {
		if re.MatchString(s) && len(strings.Fields(s)) < 12 {
			return true
		}
	}
	l := strings.ToLower(s)
	return strings.Contains(l, "wordle") || strings.Contains(l, "hangman") || strings.Contains(l, "guesses left") || strings.Contains(l, "your move")
}

// ---- training in the background ----

const autoTrainEvery = 50 // new liked examples needed before training again

var autoOnce sync.Once

func lastTrainFile() string { return filepath.Join(RatingsDir(), "last-trained") }

func newSinceLastTrain() int {
	var since time.Time
	if st, err := os.Stat(lastTrainFile()); err == nil {
		since = st.ModTime()
	}
	ratingsMu.Lock()
	defer ratingsMu.Unlock()
	n := 0
	for _, r := range loadRatings() {
		if r.Good && r.Time.After(since) {
			n++
		}
	}
	return n
}

func pluggedIn() bool {
	out, err := exec.Command("pmset", "-g", "batt").Output()
	return err != nil || strings.Contains(string(out), "AC Power") // no battery info: a desktop Mac
}

// StartAutoTrain checks every 30 minutes and runs script (train.sh) when there are enough new
// examples and the Mac is plugged in. One run at a time; the log is in spark-training/last-train.log.
func StartAutoTrain(script string) {
	autoOnce.Do(func() {
		if _, err := os.Stat(script); err != nil {
			return
		}
		go func() {
			time.Sleep(5 * time.Minute) // let Spark start up first
			for {
				if newSinceLastTrain() >= autoTrainEvery && pluggedIn() {
					runTraining(script)
				}
				time.Sleep(30 * time.Minute)
			}
		}()
	})
}

func runTraining(script string) {
	os.MkdirAll(RatingsDir(), 0o700)
	log, err := os.Create(filepath.Join(RatingsDir(), "last-train.log"))
	if err != nil {
		return
	}
	defer log.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/nice", "-n", "10", "/bin/bash", script)
	cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin:"+filepath.Dir(os.Args[0])+":"+filepath.Join(filepath.Dir(os.Args[0]), "..", "Resources"))
	cmd.Stdout, cmd.Stderr = log, log
	if cmd.Run() == nil {
		now := time.Now()
		os.WriteFile(lastTrainFile(), []byte(now.Format(time.RFC3339)), 0o600)
		Notify("Spark AI learned something new", "spark-trained has been updated with your latest chats")
	} else {
		// try again later, not every 30 minutes
		os.WriteFile(lastTrainFile(), []byte("failed"), 0o600)
	}
}
