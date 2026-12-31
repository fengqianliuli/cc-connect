package feishu

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/cc-connect/core"
)

// Split before persisting the outbox so a failed page never replays its siblings.
func SplitTaskAnswer(text string) []string {
	pages := taskPages(text, 3400)
	if len(pages) > 1 {
		for i, page := range pages {
			pages[i] = fmt.Sprintf("**%d / %d**\n\n%s", i+1, len(pages), page)
		}
	}
	return pages
}

// AnswerPages keeps page numbers in the navigation row instead of the Markdown.
func AnswerPages(text string) []string {
	const budget = 3000
	var pages []string
	for _, part := range splitMarkdownByTables(text, feishuCardTableLimit) {
		// Do not isolate a short lead just because the answer contains many lines.
		if utf8.RuneCountInString(part) <= budget && CanFitAnswer(part) {
			pages = append(pages, part)
			continue
		}
		start := len(pages)
		for _, chunk := range taskPages(part, budget) {
			n := len(pages)
			// A short lead can share a page with a full-size table chunk.
			limit := budget
			if n == start+1 && utf8.RuneCountInString(pages[start]) <= 240 {
				limit += 242
			}
			if n > start && utf8.RuneCountInString(pages[n-1])+2+utf8.RuneCountInString(chunk) <= limit &&
				!(strings.HasSuffix(pages[n-1], "|") && strings.HasPrefix(chunk, "|")) {
				pages[n-1] += "\n\n" + chunk
			} else {
				pages = append(pages, chunk)
			}
		}
	}
	return pages
}

const answerTableRows = 32

// CanFitAnswer checks table boundaries before building a single folded card.
func CanFitAnswer(text string) bool {
	if len(text) > maxRichCardJSONBytes {
		return false
	}
	tables := findMarkdownTablesOutsideCodeBlocks(text)
	if len(tables) > feishuCardTableLimit {
		return false
	}
	for _, t := range tables {
		if strings.Count(t.raw, "\n") > answerTableRows+1 {
			return false
		}
	}
	return true
}

// AnswerFits measures the serialized interactive card including controls.
// Reserve space for the locked vote so a click cannot change pagination.
func AnswerFits(card GatewayCard, buttons [][2]string) bool {
	card.Rating = "down"
	raw, err := renderGatewayCard(strings.Repeat("0", 32), card, buttons, "bsw_control", "2")
	return err == nil && len(raw) <= maxRichCardJSONBytes
}

func taskPages(text string, budget int) []string {
	var pages []string
	appendText := func(s string) {
		if strings.TrimSpace(s) != "" {
			pages = append(pages, core.SplitMessageCodeFenceAware(strings.TrimSpace(s), budget)...)
		}
	}
	for _, part := range splitMarkdownByTables(text, feishuCardTableLimit) {
		if utf8.RuneCountInString(part) <= budget && CanFitAnswer(part) {
			pages = append(pages, part)
			continue
		}
		start := 0
		for _, table := range findMarkdownTablesOutsideCodeBlocks(part) {
			lines := strings.Split(table.raw, "\n")
			if len(lines) < 3 {
				continue
			}
			appendText(part[start:table.start])
			start = table.end
			header := strings.Join(lines[:2], "\n")
			if utf8.RuneCountInString(header) > budget/2 {
				appendText(table.raw)
				continue
			}
			current := header
			count := 0
			for _, row := range lines[2:] {
				if count == answerTableRows || utf8.RuneCountInString(current)+1+utf8.RuneCountInString(row) > budget {
					if count > 0 {
						appendText(current)
					}
					current = header
					count = 0
				}
				current += "\n" + row
				count++
			}
			if count > 0 {
				appendText(current)
			}
		}
		appendText(part[start:])
	}
	if len(pages) < 2 {
		return []string{text}
	}
	return pages
}
