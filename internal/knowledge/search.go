package knowledge

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	codeWeight = 4
	wordWeight = 2
	// Share of the query a text must cover, unless it names the same code.
	minCoverage = 0.3
	// MaxDistance is the cosine distance beyond which a case is unrelated.
	MaxDistance = 0.4
)

var searchWord = regexp.MustCompile(`[a-z0-9]+(?:[_.-][a-z0-9]+)*|[^\P{L}a-z]+`)

// terms weighs the codes and words of a text, and the character pairs of
// scripts that do not separate words.
func terms(text string) map[string]float64 {
	out := map[string]float64{}
	for _, word := range searchWord.FindAllString(strings.ToLower(strings.ReplaceAll(fold(text), hidden, " ")), -1) {
		runes := []rune(word)
		switch {
		case runes[0] >= utf8.RuneSelf && unicode.IsOneOf([]*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana}, runes[0]):
			if len(runes) == 1 {
				out[word] = 1
			}
			for i := range len(runes) - 1 {
				out[string(runes[i:i+2])] = 1
			}
		case strings.ContainsAny(word, "0123456789"):
			// Only the whole code counts, so E-17 never matches E-170.
			if len(runes) > 1 {
				out[word] = codeWeight
			}
		case len(runes) > 1:
			out[word] = wordWeight
		}
	}
	return out
}

// Query is a prepared literal search.
type Query struct {
	terms map[string]float64
	total float64
}

func NewQuery(text string) Query {
	q := Query{terms: terms(text)}
	for _, weight := range q.terms {
		q.total += weight
	}
	return q
}

// Score is zero for a text that shares too little with the query.
func (q Query) Score(text string) float64 {
	found := terms(text)
	score, code := 0.0, false
	for term, weight := range q.terms {
		if found[term] > 0 {
			score += weight
			code = code || weight == codeWeight
		}
	}
	if score == 0 || !code && score < minCoverage*q.total {
		return 0
	}
	return score / q.total
}

// Fuse merges rankings by reciprocal rank. Earlier lists win ties.
func Fuse(lists ...[]string) []string {
	const k = 60
	scores := map[string]float64{}
	var ids []string
	for _, list := range lists {
		for i, id := range list {
			if _, ok := scores[id]; !ok {
				ids = append(ids, id)
			}
			scores[id] += 1 / float64(k+i+1)
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(scores[b], scores[a]) })
	return ids
}
