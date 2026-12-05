package main

import "testing"

func TestFoldSearchTextIgnoresCaseAndAccents(t *testing.T) {
	if got := foldSearchText("Këpucë Çantë ÉLITE"); got != "kepuce cante elite" {
		t.Fatalf("foldSearchText = %q", got)
	}
	if len([]rune(foldFrom)) != len([]rune(foldTo)) {
		t.Fatal("foldFrom and foldTo must pair up letter by letter")
	}
}

func TestSearchTSQueryUsesPrefixesAndSynonyms(t *testing.T) {
	cases := map[string]string{
		"Handy Samsung":    "(telefon:* | celular:* | smartphone:* | handy:* | mobil:* | mobile:*) & (samsung:*)",
		"iph":              "(iph:*)",
		"a'b & c | !d:*":   "(a:*) & (b:*) & (c:*) & (d:*)",
		"  ---  ":          "",
		"Këpucë këpucë 42": "(kepuce:* | atlete:* | patika:* | sneakers:* | shoes:*) & (42:*)",
	}
	for query, want := range cases {
		if got := searchTSQuery(query, false); got != want {
			t.Errorf("searchTSQuery(%q) = %q, want %q", query, got, want)
		}
	}
	if got := searchTSQuery("ora samsung", true); got != "(ore:* | ora:* | sahat:* | watch:* | smartwatch:*) | (samsung:*)" {
		t.Errorf("relaxed searchTSQuery = %q", got)
	}
}

func TestCorrectQueryFixesTyposAgainstTheCatalogue(t *testing.T) {
	vocabulary := map[string]int{"iphone": 9, "macbook": 4, "braun": 2, "frigorifer": 3, "airpods": 2, "pro": 6, "air": 5}
	cases := []struct {
		query, want string
		changed     bool
	}{
		{"iphnoe", "iphone", true},          // swapped letters: one edit
		{"Iphone 17", "iphone 17", false},   // known word; digits kept
		{"macbok pro", "macbook pro", true}, // missing letter
		{"frigoriferr", "frigorifer", true}, // extra letter
		{"brann", "braun", true},            // one substitution in a five-letter word
		{"mac", "mac", false},               // too short to correct
		{"airp", "airp", false},             // the start of a catalogue word
		{"telefon", "telefon", false},       // a synonym, handled by searchTSQuery
		{"xyzzyq", "xyzzyq", false},         // nothing close
		{"brxyn", "brxyn", false},           // two edits in a five-letter word is too many
	}
	for _, c := range cases {
		got, changed := correctQuery(c.query, vocabulary)
		if changed != c.changed || (changed && got != c.want) {
			t.Errorf("correctQuery(%q) = %q, %v; want %q, %v", c.query, got, changed, c.want, c.changed)
		}
	}
}

func TestEditDistanceCountsASwapAsOneEdit(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		limit int
		want  int
	}{
		{"iphnoe", "iphone", 2, 1},
		{"kitten", "sitting", 3, 3},
		{"kitten", "sitting", 1, 2}, // gives up past the limit
		{"", "abc", 3, 3},
		{"ëa", "eä", 2, 2},
	} {
		if got := editDistance(c.a, c.b, c.limit); got != c.want {
			t.Errorf("editDistance(%q, %q, %d) = %d, want %d", c.a, c.b, c.limit, got, c.want)
		}
	}
}
