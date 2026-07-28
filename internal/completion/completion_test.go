package completion

import (
	"reflect"
	"testing"
)

func TestBuildCandidatesOfferUnusedFlags(t *testing.T) {
	tests := []struct {
		arguments []string
		want      []string
	}{
		{[]string{"--"}, []string{"--path", "--target"}},
		{[]string{"--target", "ios", "--"}, []string{"--path"}},
		{[]string{"--path", "/tmp/build", "--"}, []string{"--target"}},
		{[]string{"--target", "i"}, nil},
	}
	for _, test := range tests {
		if got := buildCandidates(test.arguments); !reflect.DeepEqual(got, test.want) {
			t.Errorf("buildCandidates(%q) = %q, want %q", test.arguments, got, test.want)
		}
	}
}
