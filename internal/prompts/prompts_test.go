package prompts

import (
	"strings"
	"testing"
)

func TestSystemNoteShape(t *testing.T) {
	got := System()
	intro := strings.Index(got, "<h2>在做什麼</h2>")
	flow := strings.Index(got, "<h2>怎麼走</h2>")
	explain := strings.Index(got, "<h2>解釋</h2>")
	watch := strings.Index(got, "<h2>注意</h2>")
	if intro < 0 || flow < intro || explain < flow || watch < explain {
		t.Fatalf("section order intro=%d flow=%d explain=%d watch=%d", intro, flow, explain, watch)
	}
	if !strings.Contains(got, "3 to 6 short sentences") || !strings.Contains(got, "1 or 2 short sentences") {
		t.Fatal("missing intro or explanation length limits")
	}
}
