package api

import "testing"

func TestMatchesETag(t *testing.T) {
	for _, tt := range []struct {
		headers []string
		want    bool
	}{
		{nil, false},
		{[]string{"*"}, true},
		{[]string{`"x", *`}, false},
		{[]string{`"abc"`}, true},
		{[]string{`W/"other", W/"abc"`}, true},
		{[]string{`"more,here"`, ` "abc" , "other"`}, true},
		{[]string{`"other,abc"`}, false},
		{[]string{`"abc"junk`}, false},
		{[]string{`abc`}, false},
	} {
		if got := matchesETag(tt.headers, `W/"abc"`); got != tt.want {
			t.Errorf("%q = %v, want %v", tt.headers, got, tt.want)
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for _, tt := range []struct {
		headers []string
		want    bool
	}{
		{nil, false},
		{[]string{"br, GZip; q=0.5"}, true},
		{[]string{"br", "gzip"}, true},
		{[]string{"gzip;q=0.000, *"}, false},
		{[]string{"*;q=1", "gzip; Q=0"}, false},
		{[]string{"*;q=0, gzip"}, true},
		{[]string{"br, *"}, true},
		{[]string{"gzip;q=bad"}, false},
		{[]string{"xgzip"}, false},
	} {
		if got := acceptsGzip(tt.headers); got != tt.want {
			t.Errorf("%q = %v, want %v", tt.headers, got, tt.want)
		}
	}
}
