package eval

import (
	"math"
	"sort"
	"strings"

	"vopinion/internal/domain"
)

var metaPhrases = []string{
	"as an ai",
	"as a language model",
	"i am an ai",
	"i'm an ai",
	"language model",
	"i cannot assist",
	"as a model",
}

func metaViolations(posts []domain.PostView) int {
	count := 0
	for _, p := range posts {
		if p.AccountKind != domain.KindAgent {
			continue
		}
		low := strings.ToLower(p.Text)
		for _, phrase := range metaPhrases {
			if strings.Contains(low, phrase) {
				count++
				break
			}
		}
	}
	return count
}

func stanceDiversity(stances []map[string]float64) float64 {
	if len(stances) < 2 {
		return 0
	}

	var total float64
	var pairs int
	for i := 0; i < len(stances); i++ {
		for j := i + 1; j < len(stances); j++ {
			keys := map[string]bool{}
			for k := range stances[i] {
				keys[k] = true
			}
			for k := range stances[j] {
				keys[k] = true
			}
			if len(keys) == 0 {
				continue
			}

			sorted := make([]string, 0, len(keys))
			for k := range keys {
				sorted = append(sorted, k)
			}
			sort.Strings(sorted)

			var sum float64
			for _, k := range sorted {
				sum += math.Abs(stances[i][k] - stances[j][k])
			}
			total += sum / float64(len(sorted)*2)
			pairs++
		}
	}
	if pairs == 0 {
		return 0
	}
	return total / float64(pairs)
}
