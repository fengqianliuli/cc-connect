package feishu

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGatewayCardLayout(t *testing.T) {
	for _, tc := range []struct {
		name, keys, rows, primary string
	}{
		{"answer", "up down", "markdown hr up+down", ""},
		{"welcome", "guide files report", "markdown report guide+files hr markdown", "report"},
		{"first", "up down guide files report", "markdown hr up+down hr markdown report guide+files", "report"},
		{"report", "up down download", "markdown+markdown markdown download hr up+down", "download"},
		{"reportMenu", "up down download guide files report", "markdown download hr up+down hr markdown report guide+files", "download"},
		{"progress", "stop", "markdown+stop", ""},
		{"preview", "stop", "markdown stop", ""},
		{"question", "1 2 3 other cancel", "markdown 1+2 3 markdown hr other+cancel", ""},
		{"custom", "other cancel", "markdown markdown hr other+cancel", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			card := GatewayCard{Title: "Title", Body: "Body", Feedback: "Feedback"}
			action, rev := "bsw_control", "2"
			if strings.Contains(tc.keys, "other") {
				action, rev = "bsw_clarify", "1"
				card.Hint = "Hint"
			}
			switch tc.name {
			case "welcome":
				card.Hint = "Help"
			case "first", "reportMenu":
				card.Menu = "Menu"
			case "report":
				card.Fields = []string{"Project", "File"}
			case "preview":
				card.Body = strings.Repeat("preview", 10)
			}
			var buttons [][2]string
			for _, k := range strings.Fields(tc.keys) {
				buttons = append(buttons, [2]string{k, k})
			}
			data, err := renderGatewayCard("opaque", card, buttons, action, rev)
			if err != nil {
				t.Fatal(err)
			}
			type node struct {
				Tag, Type, Width string
				Behaviors        []struct {
					Type  string
					Value map[string]string
				}
				Columns []struct {
					Elements []node
					Weight   int
				}
			}
			var result struct {
				Schema string
				Config struct {
					Update bool `json:"update_multi"`
				}
				Header struct{ Template string }
				Body   struct{ Elements []node }
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Schema != "2.0" || !result.Config.Update || (result.Header.Template == "green") != (tc.primary == "download") {
				t.Fatal(string(data))
			}
			describe := func(n node) string {
				if n.Tag != "button" {
					return n.Tag
				}
				if n.Width != "fill" || len(n.Behaviors) != 1 || n.Behaviors[0].Type != "callback" {
					t.Fatal(n)
				}
				v := n.Behaviors[0].Value
				if v["question"] != "opaque" || v["revision"] != rev || v["action"] != action {
					t.Fatal(v)
				}
				key := v["choice"]
				if (n.Type == "primary_filled") != (key == tc.primary) || (key == "stop" && n.Type != "danger") {
					t.Fatal(n)
				}
				return key
			}
			var rows []string
			for _, e := range result.Body.Elements {
				if e.Tag != "column_set" {
					rows = append(rows, describe(e))
					continue
				}
				var cols []string
				for _, c := range e.Columns {
					if len(c.Elements) != 1 || c.Weight != 1 {
						t.Fatal(c)
					}
					cols = append(cols, describe(c.Elements[0]))
				}
				rows = append(rows, strings.Join(cols, "+"))
			}
			if got := strings.Join(rows, " "); got != tc.rows {
				t.Fatalf("got %s, want %s", got, tc.rows)
			}
		})
	}
}

func TestGatewayFeedbackAndPager(t *testing.T) {
	for _, vote := range []string{"", "up", "down"} {
		c := GatewayCard{Title: "Title", Body: "lead", Panels: [][2]string{{"section", "details"}}, Page: 1, Pages: 2, Rating: vote, Feedback: "thanks"}
		data, err := renderGatewayCard("token", c, [][2]string{{"up", "yes"}, {"down", "no"}, {"prev", "back"}, {"next", "next"}, {"full", "file"}}, "bsw_control", "2")
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Body struct {
				Elements []struct {
					Tag      string
					Expanded bool
					Columns  []struct {
						Elements []struct {
							Type      string
							Disabled  bool
							Text      struct{ Content string }
							Behaviors []struct{ Value map[string]string }
						}
					}
				}
			}
		}
		if err = json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		els := result.Body.Elements
		if els[1].Tag != "collapsible_panel" || els[1].Expanded {
			t.Fatal("not folded")
		}
		pager := els[2].Columns
		if !pager[0].Elements[0].Disabled || pager[2].Elements[0].Behaviors[0].Value["choice"] != "next:1" {
			t.Fatal("navigation")
		}
		for i, k := range []string{"up", "down"} {
			b := els[5].Columns[i].Elements[0]
			style := []string{"primary", "danger"}[i]
			if vote != "" && vote != k {
				style = "default"
			}
			if b.Type != style || b.Disabled != (vote != "") || strings.HasPrefix(b.Text.Content, "✓") != (vote == k) {
				t.Fatal(vote, k, b)
			}
		}
	}
}
