//go:build darwin && cgo

package core

import (
	"encoding/json"
	"testing"
)

// The categories macOS registers: the buttons' and the done notification's
// reply field, in the page's language.
func TestCategoriesJSON(t *testing.T) {
	var cats []struct {
		ID      string `json:"id"`
		Actions []struct {
			ID, Title string
		} `json:"actions"`
		Reply *struct {
			Button      string `json:"button"`
			Placeholder string `json:"placeholder"`
		} `json:"reply"`
	}
	if err := json.Unmarshal([]byte(categoriesJSON("vi")), &cats); err != nil {
		t.Fatal(err)
	}
	if len(cats) != len(AnswerCategories("vi"))+1 {
		t.Fatalf("%d categories", len(cats))
	}
	last := cats[len(cats)-1]
	if last.ID != categoryReply || last.Actions == nil || len(last.Actions) != 0 || last.Reply == nil ||
		last.Reply.Button != "Gửi" || last.Reply.Placeholder != "Nhắn cho agent" {
		t.Fatalf("reply %+v", last)
	}
	for _, c := range cats[:len(cats)-1] {
		if c.Reply != nil || len(c.Actions) == 0 {
			t.Fatalf("%+v", c)
		}
	}
}
