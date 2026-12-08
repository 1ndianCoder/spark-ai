//go:build windows || darwin

package tools

// Spark AI: what people say about a restaurant or shop. Searches the web (DuckDuckGo, no key)
// for its reviews and its Uber Eats page, pulls out the star ratings it finds (Uber Eats,
// Google, Tripadvisor, Zomato…) and the good and bad things reviewers mention. The chat draws
// the result as a reviews card; the model explains why it's good or bad.
//
// Uber Eats and Google pages need a browser and sign-in to read in full, so their ratings come
// from what search results show about them; full review text comes from pages that can be read.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ollama/ollama/app/localtools"
)

type PlaceReviews struct{}

func (p *PlaceReviews) Name() string { return "place_reviews" }

func (p *PlaceReviews) Description() string {
	return "Get reviews for a restaurant, cafe or shop: star ratings from Uber Eats, Google, Tripadvisor and others, plus the good and bad things reviewers say. The app shows the result as a reviews card; then explain in a few sentences why it's good or bad, using only what the tool found."
}

func (p *PlaceReviews) Prompt() string { return "" }

func (p *PlaceReviews) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string", "description": "The place's name, e.g. \"Japanese Hotspot Buffet\""},
			"area": map[string]any{"type": "string", "description": "Suburb or city, e.g. \"Haymarket Sydney\""},
		},
		"required": []string{"name"},
	}
}

type Rating struct {
	Source string  `json:"source"`
	Stars  float64 `json:"stars"`
	Count  string  `json:"count,omitempty"`
	URL    string  `json:"url"`
}

type Quote struct {
	Text   string `json:"text"`
	Source string `json:"source"`
	URL    string `json:"url"`
}

type ReviewsResponse struct {
	Name    string   `json:"name"`
	Area    string   `json:"area,omitempty"`
	Average float64  `json:"average,omitempty"`
	Ratings []Rating `json:"ratings"`
	Good    []Quote  `json:"good"`
	Bad     []Quote  `json:"bad"`
	Note    string   `json:"note,omitempty"`
}

var (
	// "4.5 (1,000+)" (Uber Eats), "4.3 stars", "Rating: 4.2/5", "4.0 out of 5", "★ 4.6"
	ratingRes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b([1-5][.,]\d)\s*\(\s*([\d,]+\+?)\s*(?:ratings?|reviews?)?\s*\)`),
		regexp.MustCompile(`(?i)(?:rating|rated)[:\s]*([1-5](?:[.,]\d)?)\s*(?:/\s*5|out of 5|stars?)?(?:[^\d]{0,20}?([\d,]+\+?)\s*(?:reviews?|ratings?))?`),
		regexp.MustCompile(`(?i)\b([1-5][.,]\d)\s*(?:/\s*5|out of 5|stars?|★)(?:[^\d]{0,20}?([\d,]+\+?)\s*(?:reviews?|ratings?))?`),
		regexp.MustCompile(`★\s*([1-5][.,]\d)`),
	}
	googleRating     = regexp.MustCompile(`(?i)\b([1-5][.,]\d)[^\d]{0,12}?\(?([\d,.]+[kK]?)\)?\s*Google reviews?`)
	genericPlaceWord = map[string]bool{"japanese": true, "chinese": true, "korean": true, "thai": true, "indian": true, "italian": true,
		"vietnamese": true, "buffet": true, "restaurant": true, "cafe": true, "bar": true, "grill": true, "kitchen": true, "sushi": true,
		"ramen": true, "pizza": true, "house": true, "shop": true, "bistro": true, "eatery": true, "dining": true, "hotpot": true, "bbq": true}
	listPage      = regexp.MustCompile(`(?i)\b(best|top \d+|\d+ best)\b.*\b(in|near)\b`)
	siteJunk      = regexp.MustCompile(`your location|cookies?|sign (in|up)|log ?in|subscribe|newsletter|privacy|terms of|javascript|browser|search by|find .{0,30}reviews of|discover .{0,20}best|events in town|book a table|\bwe use\b|click here|download the app`)
	sentenceSplit = regexp.MustCompile(`[.!?\n]+`)
	goodWords     = strings.Fields("delicious tasty fresh great amazing excellent friendly fantastic yummy love loved best good generous variety value quick clean awesome recommend perfect nice")
	badWords      = strings.Fields("rude slow dirty expensive overpriced bland stale disappointing terrible awful worst bad wait waited small poor greasy never soggy overcooked undercooked noisy crowded")
	sources       = map[string]string{"ubereats.com": "Uber Eats", "google.": "Google", "tripadvisor.": "Tripadvisor", "zomato.": "Zomato",
		"yelp.": "Yelp", "doordash.com": "DoorDash", "menulog.": "Menulog", "facebook.com": "Facebook", "restaurantguru.": "Restaurant Guru", "broadsheet.": "Broadsheet", "timeout.": "Time Out"}
)

func sourceName(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return "Web"
	}
	h := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	for k, v := range sources {
		if strings.Contains(h, k) {
			return v
		}
	}
	return h
}

func findRating(text string) (float64, string, bool) {
	for _, re := range ratingRes {
		if m := re.FindStringSubmatch(text); m != nil {
			v, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
			if err != nil || v < 1 || v > 5 {
				continue
			}
			count := ""
			if len(m) > 2 {
				count = m[2]
			}
			return v, count, true
		}
	}
	return 0, "", false
}

func hasWord(s string, words []string) int {
	n := 0
	for _, w := range words {
		if regexp.MustCompile(`\b` + w + `\b`).MatchString(s) {
			n++
		}
	}
	return n
}

// review-like sentences that mention the place's food/service, sorted into good and bad
func sortQuotes(text, source, link string, good, bad *[]Quote, seen map[string]bool) {
	for _, s := range sentenceSplit.Split(text, -1) {
		s = strings.TrimSpace(s)
		if len(s) < 25 || len(s) > 220 || seen[strings.ToLower(s)] {
			continue
		}
		l := strings.ToLower(s)
		if siteJunk.MatchString(l) {
			continue
		}
		g, b := hasWord(l, goodWords), hasWord(l, badWords)
		if regexp.MustCompile(`\bnot (good|great|fresh|tasty|worth)\b`).MatchString(l) {
			g, b = 0, b+1
		}
		switch {
		case g > b && g > 0:
			*good = append(*good, Quote{s, source, link})
		case b > g && b > 0:
			*bad = append(*bad, Quote{s, source, link})
		default:
			continue
		}
		seen[l] = true
	}
}

func (p *PlaceReviews) Execute(ctx context.Context, args map[string]any) (any, string, error) {
	name, _ := args["name"].(string)
	area, _ := args["area"].(string)
	name, area = strings.TrimSpace(name), strings.TrimSpace(area)
	if name == "" {
		return nil, "", fmt.Errorf("say which place")
	}
	if area == "" {
		area = localtools.LoadConfig().Home
	}
	out := &ReviewsResponse{Name: name, Area: area, Ratings: []Rating{}, Good: []Quote{}, Bad: []Quote{}}

	// searches at once across the big review sites, so there are at least 3 ratings
	q0 := name + " " + area
	queries := []string{q0 + " reviews", q0 + " uber eats", q0 + " tripadvisor", q0 + " google reviews", q0 + " zomato", q0 + " yelp", q0 + " restaurant guru"}
	results := make([]*SearchResponse, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Add(1)
		go func(i int, q string) {
			defer wg.Done()
			results[i], _ = fallbackSearch(ctx, q, 6)
		}(i, q)
	}
	wg.Wait()

	// the words that make this place's name its own ("hotspot" in "Japanese Hotspot Buffet");
	// a result counts only if its title or link has all of them, so other buffets don't sneak in
	var nameWords []string
	for _, w := range placeWords(name) {
		if !genericPlaceWord[w] {
			nameWords = append(nameWords, w)
		}
	}
	if len(nameWords) == 0 {
		nameWords = placeWords(name)
	}
	mentions := func(s string) bool {
		l := strings.ToLower(strings.NewReplacer("-", " ", "_", " ", "+", " ").Replace(s))
		for _, w := range nameWords {
			if !strings.Contains(l, w) {
				return false
			}
		}
		return true
	}

	seenSource := map[string]bool{}
	seenQuote := map[string]bool{}
	var pages []SearchResult
	pageSrc := map[string]bool{}
	uberLink := ""
	for _, r := range results {
		if r == nil {
			continue
		}
		for _, res := range r.Results {
			if !mentions(res.Title+" "+res.URL) || listPage.MatchString(res.Title) {
				continue
			}
			src := sourceName(res.URL)
			if v, count, ok := findRating(res.Title + " " + res.Content); ok && !seenSource[src] {
				seenSource[src] = true
				out.Ratings = append(out.Ratings, Rating{src, v, count, res.URL})
			}
			sortQuotes(res.Content, src, res.URL, &out.Good, &out.Bad, seenQuote)
			if src == "Uber Eats" && uberLink == "" {
				uberLink = res.URL
			}
			if src != "Uber Eats" && src != "Google" && src != "Facebook" && len(pages) < 6 && !pageSrc[src] {
				pageSrc[src] = true
				pages = append(pages, res)
			}
		}
	}

	// read a few review pages properly for real reviewer sentences (and ratings they show)
	var mu sync.Mutex
	for _, pg := range pages {
		wg.Add(1)
		go func(pg SearchResult) {
			defer wg.Done()
			f, err := fallbackFetch(ctx, pg.URL)
			if err != nil || f == nil {
				return
			}
			text := f.Content
			if len(text) > 30000 {
				text = text[:30000]
			}
			src := sourceName(pg.URL)
			mu.Lock()
			defer mu.Unlock()
			if v, count, ok := findRating(text); ok && !seenSource[src] {
				seenSource[src] = true
				out.Ratings = append(out.Ratings, Rating{src, v, count, pg.URL})
			}
			sortQuotes(text, src, pg.URL, &out.Good, &out.Bad, seenQuote)
		}(pg)
	}
	wg.Wait()

	// Uber Eats and Google only show ratings in a real browser: read them through the Spark
	// extension (app → browser, in the Spark tab group) when it's connected
	if localtools.BrowserConnected() {
		var urls []string
		if !seenSource["Google"] {
			urls = append(urls, "https://www.google.com/search?hl=en&q="+url.QueryEscape(q0+" reviews"))
		}
		if !seenSource["Uber Eats"] && uberLink != "" {
			urls = append(urls, uberLink)
		}
		if len(urls) > 0 {
			bctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			raw, err := localtools.BrowserDo(bctx, "open", map[string]any{"urls": urls, "read": true})
			cancel()
			var got []struct{ URL, Text string }
			if err == nil && json.Unmarshal(raw, &got) == nil {
				for i, g := range got {
					link := g.URL
					if i < len(urls) {
						link = urls[i]
					}
					src := sourceName(link)
					v, count, ok := 0.0, "", false
					if src == "Google" {
						if m := googleRating.FindStringSubmatch(g.Text); m != nil {
							v, _ = strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
							count, ok = m[2], v >= 1 && v <= 5
						}
					} else {
						v, count, ok = findRating(g.Text)
					}
					if ok && !seenSource[src] {
						seenSource[src] = true
						out.Ratings = append(out.Ratings, Rating{src, v, count, link})
					}
					sortQuotes(g.Text, src, link, &out.Good, &out.Bad, seenQuote)
				}
			}
		}
	}

	// strongest-sounding quotes first, a handful of each
	strength := func(q Quote, words []string) int { return hasWord(strings.ToLower(q.Text), words) }
	sort.SliceStable(out.Good, func(i, j int) bool { return strength(out.Good[i], goodWords) > strength(out.Good[j], goodWords) })
	sort.SliceStable(out.Bad, func(i, j int) bool { return strength(out.Bad[i], badWords) > strength(out.Bad[j], badWords) })
	if len(out.Good) > 5 {
		out.Good = out.Good[:5]
	}
	if len(out.Bad) > 5 {
		out.Bad = out.Bad[:5]
	}

	if len(out.Ratings) > 0 {
		sum := 0.0
		for _, r := range out.Ratings {
			sum += r.Stars
		}
		out.Average = float64(int(sum/float64(len(out.Ratings))*10+0.5)) / 10
	}
	switch {
	case len(out.Ratings) == 0 && len(out.Good)+len(out.Bad) == 0:
		out.Note = "Couldn't find reviews for this place online. Check the name and suburb."
	case !seenSource["Uber Eats"]:
		out.Note = "No Uber Eats rating showed up for this place (it may not be on Uber Eats)."
	}
	return out, "", nil
}
