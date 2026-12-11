package gen

import "strconv"

var syllables = []string{
	"ar", "bel", "cor", "dun", "el", "fen", "gar", "hol", "ist", "jun", "kel", "lom",
	"mar", "nor", "ost", "pel", "quin", "ros", "sal", "tor", "ul", "ven", "wil", "yar",
	"zel", "an", "bri", "cal", "del", "est", "fur", "gil", "hen", "ion", "kan", "lis",
}

var topLevel = []string{
	"services", "libs", "tools", "infra", "web", "mobile", "data", "ml", "platform",
	"build", "docs", "proto", "third_party", "experimental", "config", "tests",
	"sdk", "cli", "search", "billing", "storage", "auth", "ops", "research",
}

var exts = []string{".go", ".go", ".go", ".ts", ".ts", ".py", ".py", ".rs", ".md", ".json", ".proto", ".yaml", ".c", ".h", ".sql", ".sh"}

func word(r *RNG) string {
	n := 1 + r.Intn(3)
	s := ""
	for i := 0; i < n; i++ {
		s += syllables[r.Intn(len(syllables))]
	}
	return s
}

func fileName(r *RNG, counter int) string {
	return word(r) + "_" + strconv.FormatInt(int64(counter), 36) + exts[r.Intn(len(exts))]
}
