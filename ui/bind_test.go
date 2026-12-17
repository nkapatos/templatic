package ui_test

import (
	"testing"

	"github.com/nkapatos/templatic/ui"
)

func TestBindingDirectives(t *testing.T) {
	if got := ui.Text("count")["data-tc-text"]; got != "count" {
		t.Fatalf("Text = %v", got)
	}
	if got := ui.Model("name")["data-tc-model"]; got != "name" {
		t.Fatalf("Model = %v", got)
	}
	if got := ui.Show("open")["data-tc-show"]; got != "open" {
		t.Fatalf("Show = %v", got)
	}
	if got := ui.On("Click", "increment")["data-tc-on-click"]; got != "increment" {
		t.Fatalf("On = %v", got)
	}
	for name, fn := range map[string]func(){
		"empty": func() { ui.Text("") },
		"dash":  func() { ui.Text("a-b") },
		"event": func() { ui.On("", "x") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			fn()
		}()
	}
}
