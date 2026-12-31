package feishu

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTaskPages(t *testing.T) {
	header := "| ID | 名称 |\n|---|---|"
	body := header
	for i := 0; i < 85; i++ {
		body += fmt.Sprintf("\n| %03d | %s |", i, strings.Repeat("字", 60))
	}
	pages := SplitTaskAnswer(body)
	if len(pages) != 3 {
		t.Fatal(len(pages))
	}
	for _, p := range pages {
		if strings.Count(p, header) != 1 || utf8.RuneCountInString(p) > 3500 {
			t.Fatal("bad page")
		}
	}
	for i := 0; i < 85; i++ {
		if strings.Count(strings.Join(pages, ""), fmt.Sprintf("| %03d |", i)) != 1 {
			t.Fatal(i)
		}
	}
	for _, p := range SplitTaskAnswer("```go\n" + strings.Repeat("example\n", 1000) + "```") {
		if strings.Count(p, "```") != 2 {
			t.Fatal("unbalanced fence")
		}
	}
}

func TestAnswerPagesKeepShortTableWithContext(t *testing.T) {
	intro := "本次分析涉及四套状态机。"
	table := "| 功能组 | 状态 |\n|---|---|\n| MachineFG | startup |"
	body := intro + "\n\n" + table + "\n\n" + strings.Repeat("详细说明。\n", 68)
	if pages := AnswerPages(body); len(pages) != 1 || pages[0] != body {
		t.Fatalf("unexpected split: %d pages", len(pages))
	}
	pages := AnswerPages(body + strings.Repeat("后续说明。\n", 2000))
	if len(pages) < 2 || !strings.Contains(pages[0], table) || !strings.HasPrefix(pages[0], intro) {
		t.Fatal("intro was isolated from its table")
	}
}

func TestAnswerPagesKeepTableRows(t *testing.T) {
	const header = "| ID | 内容 |\n|---|---|"
	text := "以下条目来自当前配置。\n\n" + header
	for i := 0; i < 70; i++ {
		text += fmt.Sprintf("\n| %03d | %s |", i, strings.Repeat("字", 82))
	}
	pages := AnswerPages(text)
	if len(pages) < 3 || !strings.Contains(pages[0], header) {
		t.Fatal("isolated intro")
	}
	for _, p := range pages {
		if strings.Count(p, header) != 1 {
			t.Fatal("missing or repeated header")
		}
	}
	for i := 0; i < 70; i++ {
		if strings.Count(strings.Join(pages, ""), fmt.Sprintf("| %03d |", i)) != 1 {
			t.Fatal(i)
		}
	}
}
