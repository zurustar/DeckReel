package voicevox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func stub(f roundTrip) Client {
	c := Local()
	c.HTTP.Transport = f
	return c
}
func response(code int, s string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(s))}, nil
}
func TestTalk(t *testing.T) {
	text := "C++ & a=b 日本語\n?"
	var paths []string
	c := stub(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/speakers" {
			return response(200, `[{"name":"声","styles":[{"id":3,"type":"streaming_talk"}]}]`)
		}
		if r.Method != "POST" || r.URL.Query().Get("speaker") != "3" {
			t.Fatal(r)
		}
		if r.URL.Path == "/audio_query" {
			if r.URL.Query().Get("text") != text {
				t.Fatal(r.URL)
			}
			return response(200, `{"speedScale":1,"pitchScale":0.2}`)
		}
		var q map[string]float64
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&q) != nil || q["speedScale"] != 1.25 || q["pitchScale"] != 0.2 {
			t.Fatal(q)
		}
		return response(200, "RIFF....WAVE"+strings.Repeat("0", 40))
	})
	list, e := c.Speakers(t.Context())
	if e != nil || len(list) != 1 || list[0].Styles[0].ID != 3 {
		t.Fatal(e)
	}
	if _, e = c.Synthesize(t.Context(), text, 3, 1.25); e != nil {
		t.Fatal(e)
	}
	if strings.Join(paths, ",") != "/speakers,/audio_query,/synthesis" {
		t.Fatal(paths)
	}
}
func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		name, query, wav string
		code             int
	}{
		{"query status", "", "", 500}, {"syntax", "{", "", 200}, {"null", "null", "", 200}, {"invalid audio", "{}", "not audio", 200}, {"empty audio", "{}", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stub(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/audio_query" {
					return response(tc.code, tc.query)
				}
				return response(200, tc.wav)
			})
			if _, e := c.Synthesize(t.Context(), "secret", 3, 1); e == nil || strings.Contains(e.Error(), "secret") {
				t.Fatal(e)
			}
		})
	}
}
func TestTransportPrivacy(t *testing.T) {
	for _, err := range []error{context.Canceled, context.DeadlineExceeded} {
		c := stub(func(r *http.Request) (*http.Response, error) { return nil, err })
		if _, e := c.Synthesize(t.Context(), "secret", 3, 1); !errors.Is(e, err) || strings.Contains(e.Error(), "secret") {
			t.Errorf("unexpected error %v", e)
		}
		if _, e := c.Speakers(t.Context()); !errors.Is(e, err) {
			t.Error(e)
		}
	}
}
func TestNoRedirect(t *testing.T) {
	calls := 0
	c := stub(func(r *http.Request) (*http.Response, error) {
		calls++
		resp, e := response(307, "")
		resp.Header = http.Header{"Location": {"http://example.invalid/"}}
		return resp, e
	})
	if _, e := c.Speakers(t.Context()); e == nil || calls != 1 {
		t.Fatal(calls, e)
	}
}
func TestBadSpeed(t *testing.T) {
	c := stub(func(*http.Request) (*http.Response, error) { t.Fatal("request for invalid speed"); return nil, nil })
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, e := c.Synthesize(t.Context(), "x", 3, v); e == nil {
			t.Fatal(v)
		}
	}
}
