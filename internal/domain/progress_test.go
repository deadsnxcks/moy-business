package domain

import "testing"

func TestProgressPercent(t *testing.T) {
	tests := []struct {
		name      string
		completed int
		total     int
		want      float64
	}{
		{name: "zero total", completed: 0, total: 0, want: 0},
		{name: "empty", completed: 0, total: 20, want: 0},
		{name: "half", completed: 10, total: 20, want: 50},
		{name: "third", completed: 1, total: 3, want: 33.3},
		{name: "full", completed: 20, total: 20, want: 100},
		{name: "rounding", completed: 2, total: 3, want: 66.7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ProgressPercent(tt.completed, tt.total); got != tt.want {
				t.Fatalf("ProgressPercent(%d, %d) = %v, want %v", tt.completed, tt.total, got, tt.want)
			}
		})
	}
}
