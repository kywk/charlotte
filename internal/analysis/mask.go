package analysis

import (
	"regexp"
	"slices"
	"strings"

	"charlotte/internal/investigation"
)

func serviceAlias(n int) string {
	suffix := ""
	for n > 0 {
		n--
		suffix = string(rune('A'+n%26)) + suffix
		n /= 26
	}
	return "SVC-" + suffix
}

func packetMask(r investigation.Report, services map[string]string, known []string) func(string) string {
	ids := slices.Clone(known)
	var names []string
	for _, phase := range []map[string]investigation.Result{r.Entries, r.Downstream} {
		for _, result := range phase {
			for _, e := range result.Events {
				ids = append(ids, e.Identifiers()...)
			}
		}
	}
	mask := investigation.NewMasker(ids)
	aliases := map[string]string{}
	for name, alias := range services {
		if name != "" {
			names = append(names, regexp.QuoteMeta(name))
			aliases[strings.ToLower(name)] = alias
		}
	}
	if len(names) == 0 {
		return mask
	}
	slices.Sort(names)
	pattern, err := regexp.Compile("(?i)" + strings.Join(names, "|"))
	if err != nil {
		return func(string) string { return "[遮罩]" }
	}
	pattern.Longest()
	return func(s string) string {
		return pattern.ReplaceAllStringFunc(mask(s), func(name string) string { return aliases[strings.ToLower(name)] })
	}
}
