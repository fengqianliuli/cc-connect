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
