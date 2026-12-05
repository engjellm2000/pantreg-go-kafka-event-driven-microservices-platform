package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Search compares text without case or accents: shoppers often type "kepuce"
// for "këpucë". foldFrom/foldTo must equal the translate() in
// migrations/004_forgiving_search.sql, which folds the indexed text.
const (
	foldFrom = "ëçéèêáàâäíìîïóòôöúùûüñ"
	foldTo   = "eceeeaaaaiiiioooouuuun"
)

var foldReplacer = func() *strings.Replacer {
	from, to := []rune(foldFrom), []rune(foldTo)
	pairs := make([]string, 0, 2*len(from))
	for i := range from {
		pairs = append(pairs, string(from[i]), string(to[i]))
	}
	return strings.NewReplacer(pairs...)
}()

// foldSearchText lowercases and removes accents, like the index does.
func foldSearchText(value string) string {
	return foldReplacer.Replace(strings.ToLower(value))
}

// searchWords splits folded text into the words the full-text index holds.
func searchWords(value string) []string {
	return strings.FieldsFunc(foldSearchText(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// searchSynonyms groups words shoppers use for the same thing (folded, the
// way searchWords returns them). A search for one also finds the others.
var searchSynonyms = buildSynonyms([][]string{
	{"telefon", "celular", "smartphone", "handy", "mobil", "mobile"},
	{"laptop", "notebook", "llaptop"},
	{"kompjuter", "computer", "pc"},
	{"ore", "ora", "sahat", "watch", "smartwatch"},
	{"kufje", "headphones", "earbuds", "earphones", "degjuese"},
	{"parfum", "parfume", "aroma", "fragrance", "perfume"},
	{"televizor", "tv", "television"},
	{"kepuce", "atlete", "patika", "sneakers", "shoes"},
	{"friteze", "fryer", "airfryer"},
	{"cante", "canta", "bag", "torbe"},
	{"maice", "bluze", "tshirt", "shirt"},
	{"tablet", "tablete"},
	{"karikues", "charger", "mbushes"},
	{"kamera", "camera", "aparat"},
})

func buildSynonyms(groups [][]string) map[string][]string {
	synonyms := map[string][]string{}
	for _, group := range groups {
		folded := make([]string, 0, len(group))
		for _, word := range group {
			folded = append(folded, foldSearchText(word))
		}
		for _, word := range folded {
			synonyms[word] = folded
		}
	}
	return synonyms
}

// searchTSQuery turns a query into a to_tsquery('simple', ...) expression:
// every word matches as a prefix ("iph" finds iPhone) or as any of its
// synonyms; all words must match, or any of them when relaxed. Words are
// letters and digits only, so the expression is always valid. "" when the
// query has no words.
func searchTSQuery(query string, relaxed bool) string {
	groups := []string{}
	seen := map[string]bool{}
	for _, word := range searchWords(query) {
		if seen[word] {
			continue
		}
		seen[word] = true
		alternatives := searchSynonyms[word]
		if alternatives == nil {
			alternatives = []string{word}
		}
		terms := make([]string, 0, len(alternatives))
		for _, alternative := range alternatives {
			terms = append(terms, alternative+":*")
		}
		groups = append(groups, "("+strings.Join(terms, " | ")+")")
	}
	joiner := " & "
	if relaxed {
		joiner = " | "
	}
	return strings.Join(groups, joiner)
}

// correctQuery replaces misspelt words with the closest word of the catalogue
// ("iphnoe" -> "iphone"). A word is left alone when it is short (under four
// letters), contains a digit, is a known synonym, is in the catalogue, or
// starts a catalogue word (the shopper may still be typing). Otherwise the
// closest catalogue word within one edit (four or five letters) or two
// (longer) replaces it; swapping two neighbouring letters counts as one edit.
// Ties go to the word in more products. Returns the folded, corrected query
// and whether anything changed.
func correctQuery(query string, vocabulary map[string]int) (string, bool) {
	words := searchWords(query)
	changed := false
	for i, word := range words {
		if len([]rune(word)) < 4 || strings.IndexFunc(word, unicode.IsDigit) >= 0 ||
			searchSynonyms[word] != nil || vocabulary[word] > 0 || startsVocabularyWord(word, vocabulary) {
			continue
		}
		limit := 1
		if len([]rune(word)) >= 6 {
			limit = 2
		}
		best, bestDistance, bestCount := "", limit+1, 0
		for candidate, count := range vocabulary {
			if abs(len([]rune(candidate))-len([]rune(word))) > limit {
				continue
			}
			distance := editDistance(word, candidate, limit)
			if distance < bestDistance || (distance == bestDistance && (count > bestCount || (count == bestCount && candidate < best))) {
				best, bestDistance, bestCount = candidate, distance, count
			}
		}
		if best != "" && bestDistance <= limit {
			words[i] = best
			changed = true
		}
	}
	return strings.Join(words, " "), changed
}

func startsVocabularyWord(prefix string, vocabulary map[string]int) bool {
	for word := range vocabulary {
		if strings.HasPrefix(word, prefix) {
			return true
		}
	}
	return false
}

// editDistance is the optimal string alignment distance (insertions,
// deletions, substitutions and swaps of neighbouring letters), giving up
// with limit+1 once every alignment exceeds limit.
func editDistance(a, b string, limit int) int {
	s, t := []rune(a), []rune(b)
	previous2 := make([]int, len(t)+1)
	previous := make([]int, len(t)+1)
	current := make([]int, len(t)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(s); i++ {
		current[0] = i
		rowMin := current[0]
		for j := 1; j <= len(t); j++ {
			cost := 1
			if s[i-1] == t[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
			if i > 1 && j > 1 && s[i-1] == t[j-2] && s[i-2] == t[j-1] {
				current[j] = min(current[j], previous2[j-2]+1)
			}
			rowMin = min(rowMin, current[j])
		}
		if rowMin > limit {
			return limit + 1
		}
		previous2, previous, current = previous, current, previous2
	}
	return previous[len(t)]
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// vocabularyCache holds the catalogue's words (from the full-text index) with
// the number of products each appears in, reloaded every vocabularyTTL.
// Reading the words scans the index once, which is fine for a catalogue of
// thousands of products; a much larger one would keep a words table instead.
type vocabularyCache struct {
	mu       sync.Mutex
	words    map[string]int
	loadedAt time.Time
}

const vocabularyTTL = 5 * time.Minute

func (s *service) vocabulary(ctx context.Context) map[string]int {
	s.vocab.mu.Lock()
	defer s.vocab.mu.Unlock()
	if s.vocab.words != nil && time.Since(s.vocab.loadedAt) < vocabularyTTL {
		return s.vocab.words
	}
	rows, err := s.db.Query(ctx, `SELECT word, ndoc FROM ts_stat('SELECT search_vector FROM search_products')`)
	if err != nil {
		slog.Warn("search vocabulary unavailable; spelling is not corrected", "error", err)
		return s.vocab.words
	}
	defer rows.Close()
	words := map[string]int{}
	for rows.Next() {
		var word string
		var count int
		if rows.Scan(&word, &count) == nil && strings.IndexFunc(word, unicode.IsLetter) >= 0 {
			words[word] = count
		}
	}
	if rows.Err() != nil {
		return s.vocab.words
	}
	s.vocab.words, s.vocab.loadedAt = words, time.Now()
	return words
}
