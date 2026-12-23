// Package knowledge masks, embeds and ranks reviewed cases.
package knowledge

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"charlotte/internal/investigation"
)

const hidden = "[遮罩]"

var (
	contactMail  = regexp.MustCompile(`[\w.%+-]+@[\w.-]+`)
	contactPhone = regexp.MustCompile(`\+?\(?\d(?:[-\s().]*\d){6,}`)
	contactDigit = regexp.MustCompile(`\d`)
	contactWord  = regexp.MustCompile(`[0-9A-Za-z]+(?:[_.-][0-9A-Za-z]+)*|[^\P{L}A-Za-z]+`)
	contactPart  = regexp.MustCompile(`[0-9A-Za-z]+`)
	// Words around a name that identify nobody and appear in ordinary text.
	contactLabel = regexp.MustCompile(`聯絡人|聯絡|聯繫|姓名|電話|手機|行動|市話|分機|信箱|電子|郵件|傳真|先生|小姐|女士|太太|經理|主任|工程師|客服|報案人`)
	latinLabels  = []string{"tel", "phone", "mobile", "mail", "email", "e-mail", "ext", "line", "id", "fax", "mr", "ms", "mrs", "dr", "name", "contact"}
)

// fold maps full-width letters, digits and joiners to ASCII, so that a value
// typed either way is recognized.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' || r >= 'Ａ' && r <= 'Ｚ' || r >= 'ａ' && r <= 'ｚ' || strings.ContainsRune("＠－＋．＿", r) {
			return r - 0xFEE0
		}
		return r
	}, s)
}

// contactTerms splits a free-form contact, such as a name written together with
// a phone number, into patterns that each identify the person.
func contactTerms(contact string) []string {
	var terms []string
	add := func(s string) {
		if utf8.RuneCountInString(s) >= 2 && !slices.Contains(latinLabels, strings.ToLower(s)) {
			terms = append(terms, regexp.QuoteMeta(s))
		}
	}
	contact = contactMail.ReplaceAllStringFunc(contact, func(mail string) string {
		local, _, _ := strings.Cut(mail, "@")
		add(mail)
		add(local)
		return " "
	})
	contact = contactPhone.ReplaceAllStringFunc(contact, func(phone string) string {
		terms = append(terms, strings.Join(contactDigit.FindAllString(phone, -1), `[-\s().]*`))
		return " "
	})
	for _, word := range contactWord.FindAllString(contact, -1) {
		if contactLabel.ReplaceAllString(word, "") == "" {
			continue
		}
		add(word)
		for _, name := range strings.Fields(contactLabel.ReplaceAllString(word, " ")) {
			add(name)
		}
		for _, part := range contactPart.FindAllString(word, -1) {
			add(part)
		}
	}
	return terms
}

// NewMask hides the known identifiers of one case. It extends the masker used
// for logs, which ignores values shorter than four characters. A single
// character cannot be hidden without destroying the text, so it stays.
func NewMask(contact string, ids []string) func(string) string {
	terms := contactTerms(fold(contact))
	folded := make([]string, len(ids))
	for i, id := range ids {
		folded[i] = strings.TrimSpace(fold(id))
		if n := utf8.RuneCountInString(folded[i]); n == 2 || n == 3 {
			terms = append(terms, regexp.QuoteMeta(folded[i]))
		}
	}
	mask := investigation.NewMasker(folded)
	if len(terms) == 0 {
		return func(s string) string { return mask(fold(s)) }
	}
	// Short values only match whole words, or "Li" would also hide part of "click".
	for i, term := range terms {
		if wordByte(term[0]) {
			term = `(?:\b|_)` + term
		}
		if wordByte(term[len(term)-1]) {
			term += `(?:\b|_)`
		}
		terms[i] = term
	}
	short, err := regexp.Compile("(?i)" + strings.Join(terms, "|"))
	if err != nil {
		return func(string) string { return hidden }
	}
	short.Longest()
	return func(s string) string {
		s = mask(fold(s))
		// A match may consume the underscore that delimits the next one.
		for range 2 {
			s = short.ReplaceAllString(s, hidden)
		}
		return s
	}
}

func wordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
