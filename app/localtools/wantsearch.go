package localtools

import "regexp"

// Spark AI: there's no web search button. Spark searches when the message asks for something
// it can't know offline: "search for", "look up", "research", "find out", latest news, prices,
// weather, places and reviews.
var wantsSearch = regexp.MustCompile(`(?i)\b(search( for| up| the web| online)?|look (it |this |that )?up|research|find out|google|browse|on the (web|internet)|online|latest|newest|news|today'?s|this week|right now|current(ly)?|price of|how much (is|does|are)|cost of|weather|forecast|score|who won|release date|reviews?|ratings?|best .{1,40} (in|near|around) |near me|open now|restaurants?|cafes?|shops?|stores?|hotels?|where (can|do) i (buy|get|find)|when (did|was|were|is the next)|what year|who (was|were|invented|discovered|founded|won|is the (current|president|prime minister|ceo))|how many people (live|are)|population of|what (animal|bird|picture|person|face) is on|on the (australian )?\$?\d+ (cent|dollar) (coin|note))\b`)

// WantsSearch says whether a message needs the web.
func WantsSearch(msg string) bool { return wantsSearch.MatchString(msg) }
