package ui

import (
	"reflect"
	"testing"
)

func TestMatchNames(t *testing.T) {
	names := []string{"api-tf-plan", "terraform-apply", "web-TF", "ツール-tf"}
	tests := []struct {
		query string
		want  []int // item indexes
		runes [][]int
	}{
		{"", []int{0, 1, 2, 3}, nil},
		{"'", []int{0, 1, 2, 3}, nil},
		{"'-tf", []int{0, 2, 3}, [][]int{{3, 4, 5}, {3, 4, 5}, {3, 4, 5}}},
		{" 'apply ", []int{1}, [][]int{{10, 11, 12, 13, 14}}},
		{"'nomatch", nil, nil},
	}
	for _, tt := range tests {
		got := matchNames(tt.query, names)
		var idx []int
		var runes [][]int
		for _, li := range got {
			idx = append(idx, li.itemIndex)
			if li.matchedRunes != nil {
				runes = append(runes, li.matchedRunes)
			}
		}
		if !reflect.DeepEqual(idx, tt.want) {
			t.Errorf("matchNames(%q) items = %v, want %v", tt.query, idx, tt.want)
		}
		if !reflect.DeepEqual(runes, tt.runes) {
			t.Errorf("matchNames(%q) runes = %v, want %v", tt.query, runes, tt.runes)
		}
	}

	// Without "'", "-tf" fuzzy-matches "web-test-config" too; with it, not.
	scattered := []string{"web-test-config"}
	if got := matchNames("-tf", scattered); len(got) != 1 {
		t.Errorf("fuzzy -tf: got %d matches, want 1", len(got))
	}
	if got := matchNames("'-tf", scattered); len(got) != 0 {
		t.Errorf("exact '-tf: got %d matches, want 0", len(got))
	}
}
