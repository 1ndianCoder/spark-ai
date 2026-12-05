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
	"net/http"
	"net/url"
	"regexp"
	"strings"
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
}

type PlacesResponse struct {
	Area   string  `json:"area"`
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
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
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
			return nil, "", fmt.Errorf("the map search failed: %w", err)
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
			Website: web, Phone: t["phone"],
			MapLink: fmt.Sprintf("https://maps.apple.com/?q=%s&ll=%.6f,%.6f", url.QueryEscape(t["name"]), la, lo),
		})
	}
	if len(out.Places) == 0 && out.Note == "" {
		out.Note = "No places like that are on the map near there. Try web_search instead."
	}
	return out, "", nil
}
