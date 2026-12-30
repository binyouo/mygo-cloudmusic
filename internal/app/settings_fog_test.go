package app

import (
	"encoding/json"
	"testing"
)

func TestFogDefault(t *testing.T) {
	was := fogByDefault
	defer func() { fogByDefault = was }()
	for _, tc := range []struct {
		name, saved string
		byDefault   bool
		want        bool
	}{
		{"saved before, on by default", `{"fog":false}`, true, true},
		{"saved before, off by default", `{"fog":false}`, false, false},
		{"turned on before", `{"fog":true}`, false, true},
		{"turned off since", `{"fog":false,"fogChosen":true}`, true, false},
	} {
		fogByDefault = tc.byDefault
		s := parseSettings([]byte(tc.saved))
		if s.Fog != tc.want {
			t.Errorf("%s: fog %v, want %v", tc.name, s.Fog, tc.want)
		}
		// Turning it off lasts.
		s.Fog = false
		b, _ := json.Marshal(s)
		if parseSettings(b).Fog {
			t.Errorf("%s: fog turned off came back", tc.name)
		}
	}
}
