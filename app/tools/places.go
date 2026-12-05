//go:build windows || darwin

package tools

// Spark AI: find real places near somewhere, from OpenStreetMap (free, no key, no account).
//   1. Nominatim turns the area ("Haymarket, Sydney") into a map position.
//   2. Overpass lists the places around it that match what you're after
//      ("japanese restaurant", "park", "library"), with address, hours and website.
// Only the search words and the area are sent. OpenStreetMap has no star ratings, so for
// "which is best" the model should still use web_search for reviews.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type FindPlaces struct{}

const placesUA = "SparkAI/1.0 (local chat app; https://github.com/1ndianCoder/spark-ai)"

func (f *FindPlaces) Name() string { return "find_places" }

func (f *FindPlaces) Description() string {
	return "Find real places (restaurants, shops, parks, libraries, etc.) near a suburb, street or landmark using OpenStreetMap maps. Returns names, addresses, opening hours, websites and map links. Use web_search as well if the user wants reviews or which one is best."
}

func (f *FindPlaces) Prompt() string { return "" }

func (f *FindPlaces) Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"what":  map[string]any{"type": "string", "description": "What to look for, e.g. \"japanese restaurant\", \"park\", \"pharmacy\""},
			"near":  map[string]any{"type": "string", "description": "Where, e.g. \"Haymarket, Sydney\" or \"Cherrybrook NSW\""},
			"limit": map[string]any{"type": "integer", "description": "How many places to return (default 8)"},
		},
		"required": []string{"what", "near"},
	}
}

type Place struct {
	Name    string `json:"name"`
	Kind    string `json:"kind,omitempty"`
	Cuisine string `json:"cuisine,omitempty"`
	Address string `json:"address,omitempty"`
	Hours   string `json:"opening_hours,omitempty"`
	Website string `json:"website,omitempty"`
	Phone   string `json:"phone,omitempty"`
	MapLink string `json:"map_link"`
	// Spark AI extras for the card: where it is, how far, and its rating
	Lat      float64 `json:"lat,omitempty"`
	Lon      float64 `json:"lon,omitempty"`
	Distance int     `json:"distance_m,omitempty"`
	Stars    float64 `json:"stars,omitempty"`
	Reviews  string  `json:"reviews,omitempty"`
	RatedOn  string  `json:"rated_on,omitempty"`
	RatedURL string  `json:"rated_url,omitempty"`
}

type PlacesResponse struct {
	Area   string  `json:"area"`
	Lat    float64 `json:"lat,omitempty"`
	Lon    float64 `json:"lon,omitempty"`
	Places []Place `json:"places"`
	Note   string  `json:"note,omitempty"`
}

var (
	placeStop = map[string]bool{"good": true, "best": true, "really": true, "nice": true, "great": true, "top": true, "near": true,
		"the": true, "and": true, "all": true, "you": true, "can": true, "eat": true, "some": true, "cheap": true, "place": true,
		"places": true, "food": true, "find": true, "where": true, "what": true, "open": true, "now": true, "with": true}
	placeWord = regexp.MustCompile(`[a-z]{3,}`)
)

func placesGet(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", placesUA)
	wait := 25 * time.Second
	if strings.Contains(u, "/interpreter") {
		wait = 12 * time.Second // Overpass: don't hang on a busy server, try the next
	}
	resp, err := (&http.Client{Timeout: wait}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the map service said %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// the words worth matching on ("japanese", "buffet", "restaurant"); singular too
func placeWords(what string) []string {
	var ws []string
	for _, w := range placeWord.FindAllString(strings.ToLower(what), -1) {
		if placeStop[w] {
			continue
		}
		if strings.HasSuffix(w, "ies") {
			w = strings.TrimSuffix(w, "ies") + "y"
		} else if strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		ws = append(ws, w)
	}
	return ws
}

// the public Overpass servers are often busy, so try a few
var overpassServers = []string{
	"https://overpass-api.de/api/interpreter",
	"https://overpass.private.coffee/api/interpreter",
	"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	"https://overpass.kumi.systems/api/interpreter",
}

func overpass(ctx context.Context, q string, out any) error {
	var last error
	for _, s := range overpassServers {
		if last = placesGet(ctx, s+"?data="+url.QueryEscape(q), out); last == nil {
			return nil
		}
	}
	return last
}

func overpassQuery(lat, lon string, words []string, limit int) string {
	var f strings.Builder
	for _, w := range words {
		fmt.Fprintf(&f, `[~"^(amenity|shop|leisure|tourism|cuisine|name|sport|healthcare)$"~"%s",i]`, regexp.QuoteMeta(w))
	}
	return fmt.Sprintf(`[out:json][timeout:20];nwr(around:1500,%s,%s)%s["name"];out center tags %d;`, lat, lon, f.String(), limit)
}

func (f *FindPlaces) Execute(ctx context.Context, args map[string]any) (any, string, error) {
	what, _ := args["what"].(string)
	near, _ := args["near"].(string)
	if strings.TrimSpace(what) == "" || strings.TrimSpace(near) == "" {
		return nil, "", fmt.Errorf("both what and near are needed")
	}
	limit := 8
	if v, ok := args["limit"].(float64); ok && v > 0 && v <= 20 {
		limit = int(v)
	}

	var raw []map[string]any
	if err := placesGet(ctx, "https://nominatim.openstreetmap.org/search?format=jsonv2&limit=1&q="+url.QueryEscape(near), &raw); err != nil {
		return nil, "", fmt.Errorf("couldn't look up %q on the map: %w", near, err)
	}
	if len(raw) == 0 {
		return &PlacesResponse{Area: near, Note: "Couldn't find that area on the map. Try adding the city, e.g. \"Haymarket, Sydney\"."}, "", nil
	}
	lat, _ := raw[0]["lat"].(string)
	lon, _ := raw[0]["lon"].(string)
	area, _ := raw[0]["display_name"].(string)

	words := placeWords(what)
	if len(words) == 0 {
		return nil, "", fmt.Errorf("say what kind of place to look for")
	}
	var res struct {
		Elements []struct {
			Lat, Lon float64
			Center   *struct{ Lat, Lon float64 }
			Tags     map[string]string
		}
	}
	note := ""
	// all the words first; if nothing matches, drop words from the end ("japanese buffet" → "japanese")
	for n := len(words); n >= 1; n-- {
		q := overpassQuery(lat, lon, words[:n], limit)
		if err := overpass(ctx, q, &res); err != nil {
			// Overpass is busy: search the same OpenStreetMap data through Photon instead
			if out, perr := photonPlaces(ctx, words, lat, lon, area, limit); perr == nil {
				return finishPlaces(ctx, addWebPlaces(ctx, out, what, near, limit), lat, lon, near), "", nil
			}
			return nil, "", fmt.Errorf("the map search failed (the free map servers are busy, try again in a minute): %w", err)
		}
		if len(res.Elements) > 0 {
			if n < len(words) {
				note = fmt.Sprintf("Nothing on the map was tagged %q, so these match %q.", strings.Join(words, " "), strings.Join(words[:n], " "))
			}
			break
		}
	}

	out := &PlacesResponse{Area: area, Note: note}
	for _, e := range res.Elements {
		t := e.Tags
		la, lo := e.Lat, e.Lon
		if e.Center != nil {
			la, lo = e.Center.Lat, e.Center.Lon
		}
		addr := strings.TrimSpace(strings.Join(strings.Fields(t["addr:housenumber"]+" "+t["addr:street"]), " "))
		if s := t["addr:suburb"]; s != "" {
			addr = strings.Trim(addr+", "+s, ", ")
		}
		kind := t["amenity"]
		for _, k := range []string{"shop", "leisure", "tourism"} {
			if kind == "" {
				kind = t[k]
			}
		}
		web := t["website"]
		if web == "" {
			web = t["contact:website"]
		}
		out.Places = append(out.Places, Place{
			Name: t["name"], Kind: kind, Cuisine: t["cuisine"], Address: addr, Hours: t["opening_hours"],
			Website: web, Phone: t["phone"], Lat: la, Lon: lo,
			MapLink: fmt.Sprintf("https://maps.apple.com/?q=%s&ll=%.6f,%.6f", url.QueryEscape(t["name"]), la, lo),
		})
	}
	return finishPlaces(ctx, addWebPlaces(ctx, out, what, near, limit), lat, lon, near), "", nil
}

// addWebPlaces: OpenStreetMap often lists only a few restaurants, so when the map found fewer
// than 4, add places named in web search results (review sites like Restaurant Guru,
// Tripadvisor, Uber Eats). Their names come from the result titles.
var (
	camelGap = regexp.MustCompile(`([a-z])([A-Z])`)
	headline = regexp.MustCompile(`(?i)'s\b|\b(just|got|gets|is|are|opens?|opened|new|review|guide|why|how|where|we|you|our|better|now)\b`)
)

var titleCut = regexp.MustCompile(`\s+[-|–—:·]\s+|,\s`)

func addWebPlaces(ctx context.Context, out *PlacesResponse, what, near string, limit int) *PlacesResponse {
	if len(out.Places) >= 4 {
		return out
	}
	// two searches: the whole request, and just its main words ("japanese buffet Haymarket")
	res, err := fallbackSearch(ctx, what+" "+near, 10)
	if guru, gerr := fallbackSearch(ctx, strings.Join(firstN(placeWords(what), 2), " ")+" "+near, 10); gerr == nil && guru != nil {
		if res == nil {
			res, err = guru, nil
		} else {
			res.Results = append(guru.Results, res.Results...)
		}
	}
	if err != nil || res == nil {
		if len(out.Places) == 0 && out.Note == "" {
			out.Note = "No places like that are on the map near there."
		}
		return out
	}
	have := map[string]bool{}
	for _, p := range out.Places {
		have[strings.ToLower(p.Name)] = true
		for _, w := range placeWords(p.Name) {
			if !genericPlaceWord[w] && !placeStop[w] {
				have["key:"+w] = true
				break
			}
		}
	}
	words := placeWords(what)
	suburb := strings.ToLower(strings.TrimSpace(strings.Split(near, ",")[0]))
	added := 0
	for _, r := range res.Results {
		if len(out.Places) >= limit {
			break
		}
		name := strings.TrimSpace(titleCut.Split(r.Title, 2)[0])
		name = camelGap.ReplaceAllString(name, "$1 $2") // "GyunikuBuffet" → "Gyuniku Buffet"
		if len(strings.Fields(name)) > 6 || headline.MatchString(name) {
			continue // a news headline, not a place's name
		}
		if regexp.MustCompile(`instagram|facebook|tiktok|youtube|reddit|pinterest|twitter|x\.com`).MatchString(r.URL) {
			continue // posts, not places
		}
		// the name's own word ("gyuniku"), so "Buffet" alone is skipped and
		// "Gyuniku" / "Gyuniku Buffet" count as the same place
		key := ""
		for _, w := range placeWords(name) {
			if !genericPlaceWord[w] && !placeStop[w] {
				key = w
				break
			}
		}
		if key == "" || have["key:"+key] {
			continue
		}
		have["key:"+key] = true
		ln := strings.ToLower(name)
		if len(name) < 3 || len(name) > 60 || have[ln] || listPage.MatchString(r.Title) ||
			regexp.MustCompile(`(?i)^(the )?(best|top|\d+)\b|restaurants? in|things to do|menu|home|about|contact|order online|reviews?$`).MatchString(name) {
			continue
		}
		hit := false
		lt := strings.ToLower(r.Title)
		for _, w := range words {
			if strings.Contains(lt, w) {
				hit = true
			}
		}
		// about the right kind of place, and in the right area
		if !hit || (suburb != "" && !strings.Contains(strings.ToLower(r.Title+" "+r.Content+" "+r.URL), suburb)) {
			continue
		}
		have[ln] = true
		added++
		out.Places = append(out.Places, Place{
			Name: name, Kind: "found on " + sourceName(r.URL), Website: r.URL,
			MapLink: "https://maps.apple.com/?q=" + url.QueryEscape(name+" "+near),
		})
	}
	if added > 0 && out.Note == "" {
		out.Note = fmt.Sprintf("The map only had %d, so %d more came from the web.", len(out.Places)-added, added)
	}
	if len(out.Places) == 0 && out.Note == "" {
		out.Note = "Couldn't find places like that near there."
	}
	return out
}

// photonPlaces searches OpenStreetMap through Photon (komoot), kept to ~3 km around the area.
// Used when every Overpass server is busy. Tries all the words, then fewer.
func photonPlaces(ctx context.Context, words []string, lat, lon, area string, limit int) (*PlacesResponse, error) {
	la, err1 := strconv.ParseFloat(lat, 64)
	lo, err2 := strconv.ParseFloat(lon, 64)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("bad position")
	}
	bbox := fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", lo-0.03, la-0.03, lo+0.03, la+0.03)
	var last error
	for n := len(words); n >= 1; n-- {
		var res struct {
			Features []struct {
				Geometry   struct{ Coordinates []float64 }
				Properties map[string]any
			}
		}
		u := fmt.Sprintf("https://photon.komoot.io/api/?q=%s&lat=%s&lon=%s&bbox=%s&limit=%d",
			url.QueryEscape(strings.Join(words[:n], " ")), lat, lon, bbox, limit)
		if last = placesGet(ctx, u, &res); last != nil {
			continue
		}
		out := &PlacesResponse{Area: area}
		for _, f := range res.Features {
			str := func(k string) string { v, _ := f.Properties[k].(string); return v }
			if str("name") == "" || len(f.Geometry.Coordinates) < 2 {
				continue
			}
			addr := strings.TrimSpace(str("housenumber") + " " + str("street"))
			if d := str("district"); d != "" {
				addr = strings.Trim(addr+", "+d, ", ")
			}
			out.Places = append(out.Places, Place{
				Name: str("name"), Kind: str("osm_value"), Address: addr,
				Lat: f.Geometry.Coordinates[1], Lon: f.Geometry.Coordinates[0],
				MapLink: fmt.Sprintf("https://maps.apple.com/?q=%s&ll=%.6f,%.6f", url.QueryEscape(str("name")), f.Geometry.Coordinates[1], f.Geometry.Coordinates[0]),
			})
		}
		if len(out.Places) > 0 {
			if n < len(words) {
				out.Note = fmt.Sprintf("Nothing on the map matched %q, so these match %q.", strings.Join(words, " "), strings.Join(words[:n], " "))
			}
			return out, nil
		}
	}
	if last != nil {
		return nil, last
	}
	return &PlacesResponse{Area: area, Note: "No places like that are on the map near there. Try web_search instead."}, nil
}

func firstN(ws []string, n int) []string {
	if len(ws) > n {
		return ws[:n]
	}
	return ws
}

// finishPlaces fills in what the card needs: a map position for places found on the web
// (looked up by name near the area), how far each is, and a star rating from review sites.
// Rated places go first, best first; then the rest by distance.
func finishPlaces(ctx context.Context, out *PlacesResponse, lat, lon, near string) *PlacesResponse {
	cla, _ := strconv.ParseFloat(lat, 64)
	clo, _ := strconv.ParseFloat(lon, 64)
	out.Lat, out.Lon = cla, clo
	suburb := strings.TrimSpace(strings.Split(near, ",")[0])
	var wg sync.WaitGroup
	for i := range out.Places {
		wg.Add(1)
		go func(p *Place) {
			defer wg.Done()
			if p.Lat == 0 && p.Lon == 0 {
				var res struct {
					Features []struct {
						Geometry   struct{ Coordinates []float64 }
						Properties struct{ Name string }
					}
				}
				bbox := fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", clo-0.05, cla-0.05, clo+0.05, cla+0.05)
				u := fmt.Sprintf("https://photon.komoot.io/api/?q=%s&lat=%s&lon=%s&bbox=%s&limit=1", url.QueryEscape(p.Name), lat, lon, bbox)
				// only trust it if the map's place has the same distinctive name word ("moyashi")
				if placesGet(ctx, u, &res) == nil && len(res.Features) > 0 && len(res.Features[0].Geometry.Coordinates) == 2 &&
					sameKey(p.Name, res.Features[0].Properties.Name) {
					p.Lon, p.Lat = res.Features[0].Geometry.Coordinates[0], res.Features[0].Geometry.Coordinates[1]
					p.MapLink = fmt.Sprintf("https://maps.apple.com/?q=%s&ll=%.6f,%.6f", url.QueryEscape(p.Name), p.Lat, p.Lon)
				}
			}
			if p.Lat == 0 && p.Lon == 0 {
				nominatimFind(ctx, p, near, cla, clo)
			}
			if p.Lat != 0 || p.Lon != 0 {
				p.Distance = int(metres(cla, clo, p.Lat, p.Lon))
			}
			p.Stars, p.Reviews, p.RatedOn, p.RatedURL = quickRating(ctx, p.Name, suburb)
		}(&out.Places[i])
	}
	wg.Wait()
	sort.SliceStable(out.Places, func(i, j int) bool {
		a, b := out.Places[i], out.Places[j]
		if (a.Stars > 0) != (b.Stars > 0) {
			return a.Stars > 0
		}
		if a.Stars != b.Stars {
			return a.Stars > b.Stars
		}
		return a.Distance < b.Distance
	})
	return out
}

// quickRating: one web search for the place's reviews; the first star rating shown about it
func quickRating(ctx context.Context, name, suburb string) (float64, string, string, string) {
	res, err := fallbackSearch(ctx, name+" "+suburb+" reviews", 6)
	if err != nil || res == nil {
		return 0, "", "", ""
	}
	key := ""
	for _, w := range placeWords(name) {
		if !genericPlaceWord[w] && !placeStop[w] {
			key = w
			break
		}
	}
	for _, r := range res.Results {
		about := strings.ToLower(r.Title + " " + r.URL)
		if key != "" && !strings.Contains(strings.NewReplacer("-", " ").Replace(about), key) {
			continue
		}
		if listPage.MatchString(r.Title) {
			continue
		}
		if v, count, ok := findRating(r.Title + " " + r.Content); ok {
			return v, count, sourceName(r.URL), r.URL
		}
	}
	return 0, "", "", ""
}

// metres between two map positions
func metres(la1, lo1, la2, lo2 float64) float64 {
	const r = 6371000
	p1, p2 := la1*math.Pi/180, la2*math.Pi/180
	dp, dl := (la2-la1)*math.Pi/180, (lo2-lo1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// nameKey: the word that makes a place's name its own ("gyuniku" in "Gyuniku Buffet")
func nameKey(name string) string {
	for _, w := range placeWords(name) {
		if !genericPlaceWord[w] && !placeStop[w] {
			return w
		}
	}
	return ""
}

func sameKey(a, b string) bool {
	k := nameKey(a)
	return k != "" && strings.Contains(strings.ToLower(b), k)
}

// Nominatim asks for at most one request a second, so lookups take turns
var nominatimMu sync.Mutex

// nominatimFind: a second way to find a web-found place on the map, by name and area.
// Kept only if it's within ~5 km and has the same name word.
func nominatimFind(ctx context.Context, p *Place, near string, cla, clo float64) {
	nominatimMu.Lock()
	defer func() { time.Sleep(time.Second); nominatimMu.Unlock() }()
	var raw []map[string]any
	if placesGet(ctx, "https://nominatim.openstreetmap.org/search?format=jsonv2&limit=1&q="+url.QueryEscape(p.Name+", "+near), &raw) != nil || len(raw) == 0 {
		return
	}
	name, _ := raw[0]["name"].(string)
	if name == "" {
		name, _ = raw[0]["display_name"].(string)
	}
	la, _ := strconv.ParseFloat(fmt.Sprint(raw[0]["lat"]), 64)
	lo, _ := strconv.ParseFloat(fmt.Sprint(raw[0]["lon"]), 64)
	if !sameKey(p.Name, name) || metres(cla, clo, la, lo) > 5000 {
		return
	}
	p.Lat, p.Lon = la, lo
	p.MapLink = fmt.Sprintf("https://maps.apple.com/?q=%s&ll=%.6f,%.6f", url.QueryEscape(p.Name), la, lo)
}
