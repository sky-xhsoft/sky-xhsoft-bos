package app

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

// A deliberately smaller UGC allowlist. Never allow arbitrary style, class or data attributes.
var richtextPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "h1", "h2", "h3", "h4", "h5", "h6", "strong", "b", "em", "i", "u", "s", "del", "span",
		"ul", "ol", "li", "blockquote", "a", "img", "table", "thead", "tbody", "tr", "th", "td", "pre", "code", "hr")
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("src", "alt", "title").OnElements("img")
	p.AllowAttrs("title").OnElements("a")
	p.AllowAttrs("colspan", "rowspan").Matching(regexp.MustCompile(`^[1-9][0-9]{0,2}$`)).OnElements("td", "th")
	p.AllowStyles("color", "background-color").Matching(regexp.MustCompile(`(?i)^(#[0-9a-f]{3,8}|[a-z]{1,20}|rgba?\([0-9.,% ]+\))$`)).Globally()
	p.AllowStyles("text-align").Matching(regexp.MustCompile(`^(left|right|center|justify)$`)).Globally()
	p.AllowStyles("text-decoration").Matching(regexp.MustCompile(`^(underline|line-through)$`)).Globally()
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowRelativeURLs(true)
	p.RequireNoFollowOnLinks(true)
	return p
}()

func validRichtextURL(s string, image bool) bool {
	if uploadedFileURL.MatchString(s) {
		return true
	}
	if strings.ContainsAny(s, "\\ \t\r\n") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil {
		return false
	}
	if !image && u.Scheme == "mailto" {
		return u.Opaque != "" && !strings.ContainsAny(u.Opaque, "<>")
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Hostname() != ""
}

// Parse the sanitized output again to narrow the UGC URL rules separately for href/src.
// Tokenizer output is re-escaped by Token.String; raw user HTML never reaches a renderer.
func sanitizeRichtext(value string) string {
	z := html.NewTokenizer(strings.NewReader(richtextPolicy.Sanitize(value)))
	var out strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		token := z.Token()
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			attrs := token.Attr[:0]
			for _, a := range token.Attr {
				if (a.Key == "href" || a.Key == "src") && !validRichtextURL(a.Val, a.Key == "src") {
					continue
				}
				attrs = append(attrs, a)
			}
			token.Attr = attrs
		}
		out.WriteString(token.String())
	}
	result := out.String()
	if richtextEmpty(result) {
		return ""
	}
	return result
}

func richtextEmpty(value string) bool {
	z := html.NewTokenizer(strings.NewReader(value))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return true
		case html.TextToken:
			if strings.TrimSpace(string(z.Text())) != "" {
				return false
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data == "img" {
				for _, a := range t.Attr {
					if a.Key == "src" && validRichtextURL(a.Val, true) {
						return false
					}
				}
			}
		}
	}
}

func richtextFileURLs(value string) []string {
	z := html.NewTokenizer(strings.NewReader(value))
	seen := map[string]bool{}
	var urls []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return urls
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		for _, a := range z.Token().Attr {
			if (a.Key == "src" || a.Key == "href") && uploadedFileURL.MatchString(a.Val) && !seen[a.Val] {
				seen[a.Val] = true
				urls = append(urls, a.Val)
			}
		}
	}
}
