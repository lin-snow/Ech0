package pagination

import (
	"errors"
	"testing"
)

func TestLimit(t *testing.T) {
	tests := []struct {
		in   int32
		want int
		bad  bool
	}{
		{-1, 0, true},
		{0, DefaultLimit, false},
		{1, 1, false},
		{MaxLimit, MaxLimit, false},
		{MaxLimit + 1, MaxLimit, false},
	}
	for _, tt := range tests {
		got, err := Limit(tt.in)
		if tt.bad {
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Limit(%d) error = %v, want ErrInvalid", tt.in, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Fatalf("Limit(%d) = %d, %v; want %d, nil", tt.in, got, err, tt.want)
		}
	}
}

func TestSort(t *testing.T) {
	got, err := Sort("", "")
	if err != nil || got.By != "created_at" || got.Order != OrderDesc {
		t.Fatalf("Sort defaults = %+v, %v", got, err)
	}
	got, err = Sort(" Created_At ", "ASC")
	if err != nil || got.TokenOrder() != "created_at:asc" {
		t.Fatalf("Sort explicit = %+v, %v", got, err)
	}
	if _, err := Sort("updated_at", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Sort(updated_at) error = %v, want ErrInvalid", err)
	}
	if _, err := Sort("", "sideways"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Sort(sideways) error = %v, want ErrInvalid", err)
	}
}

func TestHashSeparatesParts(t *testing.T) {
	if Hash("ab", "c") == Hash("a", "bc") {
		t.Fatal("length-prefixed hash collided on different part boundaries")
	}
	first, second := Hash("a", "b"), Hash("a", "b")
	if first != second {
		t.Fatal("hash is not stable")
	}
}
