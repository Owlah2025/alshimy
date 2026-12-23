package youtube

import "testing"

func TestParseDuration(t *testing.T) {
	for value, want := range map[string]int{
		"PT1H2M3S": 3723, "PT45S": 45, "PT12M": 720, "PT2H": 7200, "P1DT2S": 86402, "P2W": 1209600,
		"P0D": 0, "PT0S": 0, "P": 0, "": 0, "PT": 0, "1:02:03": 0, "PT-5S": 0, "PT1.5S": 0, "pt5s": 0,
		"PT99999999999999999999S": 0,
	} {
		if got := parseDuration(value); got != want {
			t.Errorf("parseDuration(%q) = %d, want %d", value, got, want)
		}
	}
}
