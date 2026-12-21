package data

import "testing"

func TestWaterfallTemplateVisibleTo(t *testing.T) {
	own, other := "ws-a", "ws-b"
	cases := []struct {
		tpl  WaterfallTemplate
		want bool
	}{
		{WaterfallTemplate{WorkspaceID: &own}, true},
		{WaterfallTemplate{WorkspaceID: &other}, false},
		{WaterfallTemplate{WorkspaceID: &other, IsPublic: true}, true},
		{WaterfallTemplate{WorkspaceID: &other, IsSystemTemplate: true}, true},
		{WaterfallTemplate{}, true},
	}
	for i, c := range cases {
		if got := c.tpl.visibleTo(own); got != c.want {
			t.Errorf("case %d: got %v, want %v", i, got, c.want)
		}
	}
}
