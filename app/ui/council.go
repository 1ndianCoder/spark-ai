package ui

// Spark AI: Council mode. Two agents (Spark and Forge) each come up with an idea, rate both
// ideas blind, improve the winner together, and the winner writes the final answer.
// Their work streams into the "thinking" area while it happens; the final answer streams
// as the normal reply, at which point the thinking area collapses.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/skills"
	"github.com/ollama/ollama/app/store"
	"github.com/ollama/ollama/app/ui/responses"
)

type councilAgent struct {
	name    string
	persona string
	temp    float64
}

var councilAgents = [2]councilAgent{
	{"Spark", "You are Spark, a bold, imaginative thinker. You favour original, surprising ideas over safe ones.", 1.0},
	{"Forge", "You are Forge, a practical, grounded thinker. You favour ideas that are concrete and actually work.", 0.6},
}

var councilScoreSchema = json.RawMessage(`{"type":"object","properties":{` +
	`"score_1":{"type":"integer","minimum":1,"maximum":10},` +
	`"score_2":{"type":"integer","minimum":1,"maximum":10},` +
	`"reason":{"type":"string"}},"required":["score_1","score_2","reason"]}`)

type councilRun struct {
	s        *Server
	ctx      context.Context
	w        io.Writer
	flusher  http.Flusher
	c        *api.Client
	model    string
	canThink bool
	chat     *store.Chat
	history  []api.Message
	prompt   string
	extra    string // Spark AI's skills, memories, maths help and timetable for this message
	start    time.Time
	msg      *store.Message
}

func (s *Server) runCouncil(ctx context.Context, w io.Writer, flusher http.Flusher, c *api.Client, chat *store.Chat, model string, canThink bool) error {
	last := len(chat.Messages) - 1
	r := &councilRun{
		s: s, ctx: ctx, w: w, flusher: flusher, c: c, model: model, canThink: canThink, chat: chat,
		start: time.Now(),
	}
	raw := userMessageText(chat.Messages[last:])
	r.extra = sparkExtra(raw, model, func(string) bool { return false }) // the council has no tools
	r.prompt = skills.StripCommands(raw)                                 // "/skill do x" reaches the agents as "do x"
	// a little of the conversation so far, so follow-up questions make sense
	for i := max(0, last-6); i < last; i++ {
		m := chat.Messages[i]
		if (m.Role == "user" || m.Role == "assistant") && strings.TrimSpace(m.Content) != "" {
			r.history = append(r.history, api.Message{Role: m.Role, Content: m.Content})
		}
	}

	start := r.start
	msg := store.NewMessage("assistant", "", &store.MessageOptions{Model: model})
	msg.ThinkingTimeStart = &start
	chat.Messages = append(chat.Messages, msg)
	if err := s.Store.AppendMessage(chat.ID, msg); err != nil {
		return err
	}
	r.msg = &chat.Messages[len(chat.Messages)-1]

	// 1. Both agents come up with an idea at the same time.
	ideas, err := r.both(func(a councilAgent, tok func(string)) (string, error) {
		return r.ask(a.persona+" Answer the user's actual message, using only what they asked about (don't bring up memories or topics they didn't mention). Give ONE answer or idea: a short title on the first line, then at most 3 sentences. No preamble.",
			r.prompt, a.temp, 160, nil, true, tok)
	}, func(a councilAgent) string { return "**" + a.name + "'s idea**\n" })
	if err != nil {
		return err
	}

	// 2. Both agents rate both ideas, blind: they don't know which is theirs, and the order is shuffled.
	var scores [2][2]int // scores[rater][idea]
	var reasons [2]string
	var wg sync.WaitGroup
	var rateErr [2]error
	for i, a := range councilAgents {
		wg.Add(1)
		go func() {
			defer wg.Done()
			order := [2]int{0, 1}
			if rand.IntN(2) == 1 {
				order = [2]int{1, 0}
			}
			text, err := r.ask(a.persona+" You are judging ideas fairly. Score each from 1 to 10 for how well it answers the request."+
				" Reply with JSON only. Keep the reason under 20 words.",
				fmt.Sprintf("Request: %s\n\nIdea 1:\n%s\n\nIdea 2:\n%s", r.prompt, ideas[order[0]], ideas[order[1]]),
				0.2, 80, councilScoreSchema, false, nil)
			if err != nil {
				rateErr[i] = err
				return
			}
			s1, s2, reason := parseCouncilScores(text)
			scores[i][order[0]], scores[i][order[1]] = s1, s2
			reasons[i] = reason
		}()
	}
	wg.Wait()
	for _, e := range rateErr {
		if e != nil {
			return e
		}
	}
	totals := [2]int{scores[0][0] + scores[1][0], scores[0][1] + scores[1][1]}
	win := 0
	if totals[1] > totals[0] || (totals[1] == totals[0] && rand.IntN(2) == 1) {
		win = 1
	}
	r.say("**Ratings**\n")
	for i, a := range councilAgents {
		r.say(fmt.Sprintf("- %s: Spark %d/10, Forge %d/10. %s\n", a.name, scores[i][0], scores[i][1], reasons[i]))
	}
	r.say(fmt.Sprintf("\n**%s's idea wins** (%d vs %d)\n\n", councilAgents[win].name, totals[win], totals[1-win]))

	// 3. Both agents suggest improvements to the winning idea, at the same time.
	notes, err := r.both(func(a councilAgent, tok func(string)) (string, error) {
		whose := "your partner's"
		if a.name == councilAgents[win].name {
			whose = "yours"
		}
		return r.ask(a.persona+" You are collaborating with a partner on the chosen idea. Give 2 or 3 short bullet points that make it better. Bullets only, no preamble.",
			fmt.Sprintf("Request: %s\n\nChosen idea (%s):\n%s", r.prompt, whose, ideas[win]), a.temp, 140, nil, false, tok)
	}, func(a councilAgent) string { return "**" + a.name + "'s improvements**\n" })
	if err != nil {
		return err
	}

	// 4. The winner writes the final answer, folding in both sets of improvements.
	w0 := councilAgents[win]
	var ended bool
	_, err = r.ask(w0.persona+" Write the final answer to the request: the chosen idea, upgraded with the improvements from both of you. Be clear and concise. No preamble, and don't mention the other agent or the process.",
		fmt.Sprintf("Request: %s\n\nChosen idea:\n%s\n\nImprovements from Spark:\n%s\n\nImprovements from Forge:\n%s", r.prompt, ideas[win], notes[0], notes[1]),
		0.5, 900, nil, true, func(t string) {
			if !ended {
				ended = true
				end := time.Now()
				r.msg.ThinkingTimeEnd = &end
			}
			r.msg.Content += t
			r.msg.UpdatedAt = time.Now()
			r.s.Store.UpdateLastMessage(r.chat.ID, *r.msg)
			content := t
			json.NewEncoder(r.w).Encode(responses.ChatEvent{
				EventName: "chat", Content: &content,
				ThinkingTimeStart: r.msg.ThinkingTimeStart, ThinkingTimeEnd: r.msg.ThinkingTimeEnd,
			})
			r.flusher.Flush()
		})
	if err != nil {
		return err
	}
	if r.msg.ThinkingTimeEnd == nil {
		end := time.Now()
		r.msg.ThinkingTimeEnd = &end
		r.s.Store.UpdateLastMessage(r.chat.ID, *r.msg)
	}
	return nil
}

// say adds text to the live "thinking" area (and saves it with the message).
func (r *councilRun) say(text string) {
	r.msg.Thinking += text
	r.msg.UpdatedAt = time.Now()
	r.s.Store.UpdateLastMessage(r.chat.ID, *r.msg)
	json.NewEncoder(r.w).Encode(responses.ChatEvent{EventName: "thinking", Thinking: &text, ThinkingTimeStart: r.msg.ThinkingTimeStart})
	r.flusher.Flush()
}

// both runs fn for both agents at the same time. Spark's text streams live; Forge's is held
// until Spark finishes and then streams too (by then most of it is usually ready).
func (r *councilRun) both(fn func(a councilAgent, tok func(string)) (string, error), header func(a councilAgent) string) ([2]string, error) {
	var out [2]string
	var errs [2]error
	var chans [2]chan string
	for i, a := range councilAgents {
		chans[i] = make(chan string, 4096)
		go func() {
			defer close(chans[i])
			out[i], errs[i] = fn(a, func(t string) { chans[i] <- t })
		}()
	}
	for i, a := range councilAgents {
		r.say(header(a))
		for t := range chans[i] {
			r.say(t)
		}
		r.say("\n\n")
	}
	for _, e := range errs {
		if e != nil {
			return out, e
		}
	}
	return out, nil
}

// ask sends one request to the model. withHistory includes the earlier conversation.
func (r *councilRun) ask(system, user string, temp float64, maxTokens int, format json.RawMessage, withHistory bool, tok func(string)) (string, error) {
	if format == nil && r.extra != "" { // everything but the blind rating gets Spark AI's extras
		system += "\n\n" + r.extra
	}
	msgs := []api.Message{{Role: "system", Content: system}}
	if withHistory {
		msgs = append(msgs, r.history...)
	}
	msgs = append(msgs, api.Message{Role: "user", Content: user})
	req := &api.ChatRequest{
		Model:    r.model,
		Messages: msgs,
		Format:   format,
		Options:  map[string]any{"temperature": temp, "num_predict": maxTokens},
	}
	if r.canThink {
		req.Think = &api.ThinkValue{Value: false} // skip hidden reasoning: much faster
	}
	var sb strings.Builder
	err := r.c.Chat(r.ctx, req, func(res api.ChatResponse) error {
		if res.Message.Content != "" {
			sb.WriteString(res.Message.Content)
			if tok != nil {
				tok(res.Message.Content)
			}
		}
		return nil
	})
	return strings.TrimSpace(sb.String()), err
}

func parseCouncilScores(text string) (int, int, string) {
	var d struct {
		Score1 int    `json:"score_1"`
		Score2 int    `json:"score_2"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(text), &d) == nil && d.Score1 > 0 && d.Score2 > 0 {
		return min(d.Score1, 10), min(d.Score2, 10), d.Reason
	}
	nums := []int{}
	for _, m := range regexp.MustCompile(`\b(10|[1-9])\b`).FindAllString(text, 2) {
		n, _ := strconv.Atoi(m)
		nums = append(nums, n)
	}
	nums = append(nums, 5, 5)
	return nums[0], nums[1], ""
}

// councilSmallTalk: greetings, thanks and quick replies that don't need two agents debating
var councilSmallTalk = regexp.MustCompile(`(?i)^\s*(hi+|hey+|hello+|yo|sup|hiya|g'?day|good (morning|afternoon|evening|night)|thanks?|thank you|thx|ty|ok(ay)?|k|cool|nice|great|yes|yeah|yep|no|nope|bye|cya|lol|haha+|how are (you|u)|what'?s up|wassup)( (there|spark|mate|bro|again|so much|you|u))?\s*[!.?]*\s*$`)

// councilWorthIt says whether a message is a real request for Council mode; small talk gets a normal reply
func councilWorthIt(msg string) bool {
	msg = strings.TrimSpace(skills.StripCommands(msg))
	if msg == "" || councilSmallTalk.MatchString(msg) {
		return false
	}
	return len(strings.Fields(msg)) >= 3
}
