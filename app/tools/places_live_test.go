//go:build darwin

package tools

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// go test -run TestFindPlacesLive ./app/tools/ with PLACES_LIVE=1 (uses the internet)
func TestFindPlacesLive(t *testing.T) {
	if os.Getenv("PLACES_LIVE") == "" {
		t.Skip("set PLACES_LIVE=1")
	}
	r, _, err := (&FindPlaces{}).Execute(context.Background(), map[string]any{"what": "really good all you can eat japanese buffet", "near": "Haymarket, Sydney"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(r, "", " ")
	t.Log(string(b))
}

func TestPlaceWords(t *testing.T) {
	got := placeWords("really good all you can eat Japanese buffets")
	if len(got) != 2 || got[0] != "japanese" || got[1] != "buffet" {
		t.Fatalf("got %v", got)
	}
}

func TestPlaceReviewsLive(t *testing.T) {
	if os.Getenv("PLACES_LIVE") == "" {
		t.Skip("set PLACES_LIVE=1")
	}
	r, _, err := (&PlaceReviews{}).Execute(context.Background(), map[string]any{"name": "Moyashi Japanese Hotpot Buffet", "area": "Haymarket Sydney"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(r, "", " ")
	t.Log(string(b))
}

func TestFindRating(t *testing.T) {
	for in, want := range map[string]float64{"Japanese Hotspot ★ 4.5 (1,000+)": 4.5, "Rated 4.2/5 from 300 reviews": 4.2, "4.0 out of 5 stars": 4.0} {
		if v, _, ok := findRating(in); !ok || v != want {
			t.Errorf("%q: got %v", in, v)
		}
	}
}
