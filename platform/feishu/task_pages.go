package feishu

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/cc-connect/core"
)

// Split before persisting the outbox so a failed page never replays its siblings.
func SplitTaskAnswer(text string) []string {
	const budget = 3400
	var pages []string
	appendText := func(s string) {
		if strings.TrimSpace(s) != "" {
			pages = append(pages, core.SplitMessageCodeFenceAware(strings.TrimSpace(s), budget)...)
		}
	}
	for _, part := range splitMarkdownByTables(text, feishuCardTableLimit) {
		if utf8.RuneCountInString(part) <= budget && strings.Count(part, "\n") < 40 {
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
				if count == 32 || utf8.RuneCountInString(current)+1+utf8.RuneCountInString(row) > budget {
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
	for i, page := range pages {
		pages[i] = fmt.Sprintf("**%d / %d**\n\n%s", i+1, len(pages), page)
	}
	return pages
}
