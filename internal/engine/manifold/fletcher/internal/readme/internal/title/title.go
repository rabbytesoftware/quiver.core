package title

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	longest = 40
	marks   = " :;,|–—-"
)

var (
	headingLine = regexp.MustCompile(`^ {0,3}#{1,3}[ \t]+(.*)$`)
	underline   = regexp.MustCompile(`^ {0,3}=+[ \t]*$`)
	image       = regexp.MustCompile(`!\[[^\]]*\](?:\([^)]*\)|\[[^\]]*\])`)
	link        = regexp.MustCompile(`\[([^\[\]]*)\](?:\([^)]*\)|\[[^\]]*\])?`)
	shortcode   = regexp.MustCompile(`:[a-z0-9_+-]+:`)
	closing     = regexp.MustCompile(`\s+#+\s*$`)
	inlineCode  = regexp.MustCompile("`[^`\n]+`")
	emphasis    = strings.NewReplacer("`", "", "*", "", `\`, "")
)

func Of(
	markdown string,
) string {
	found := plain(firstHeading(strings.Split(withoutHTML(markdown), "\n")))
	if utf8.RuneCountInString(found) > longest {
		return ""
	}
	return found
}

func withoutHTML(
	markdown string,
) string {
	var out strings.Builder
	isHeading := false
	tokens := html.NewTokenizer(strings.NewReader(inlineCode.ReplaceAllStringFunc(markdown, withoutTags)))
	for tokens.Next() != html.ErrorToken {
		token := tokens.Token()
		if isHeadingTag(token) {
			isHeading = token.Type == html.StartTagToken
			out.WriteString(headingMark(isHeading))
			continue
		}
		out.WriteString(textOf(token, isHeading))
	}
	return out.String()
}

func withoutTags(
	code string,
) string {
	return strings.ReplaceAll(code, "<", "&lt;")
}

func isHeadingTag(
	token html.Token,
) bool {
	isTag := token.Type == html.StartTagToken || token.Type == html.EndTagToken
	return isTag && slices.Contains([]string{"h1", "h2", "h3"}, token.Data)
}

func headingMark(
	opens bool,
) string {
	if opens {
		return "\n# "
	}
	return "\n"
}

func textOf(
	token html.Token,
	isHeading bool,
) string {
	if token.Type != html.TextToken && token.Data == "br" {
		return " "
	}
	if token.Type != html.TextToken {
		return ""
	}
	if isHeading {
		return strings.ReplaceAll(token.Data, "\n", " ")
	}
	return token.Data
}

func firstHeading(
	lines []string,
) string {
	above := ""
	for _, line := range lines {
		if found := headingLine.FindStringSubmatch(line); found != nil {
			return found[1]
		}
		if underline.MatchString(line) && above != "" {
			return above
		}
		above = strings.TrimSpace(line)
	}
	return ""
}

func plain(
	heading string,
) string {
	text := image.ReplaceAllString(heading, "")
	text = link.ReplaceAllString(text, "$1")
	text = shortcode.ReplaceAllString(text, "")
	text = closing.ReplaceAllString(text, "")
	text = strings.Map(withoutSymbol, emphasis.Replace(text))
	words := strings.Fields(text)
	for i, word := range words {
		words[i] = strings.Trim(word, "_")
	}
	return strings.Trim(strings.Join(words, " "), marks)
}

func withoutSymbol(
	r rune,
) rune {
	if unicode.In(r, unicode.So, unicode.Sk, unicode.Cf, unicode.Variation_Selector) {
		return -1
	}
	return r
}
