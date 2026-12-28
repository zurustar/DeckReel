package voicevox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func Local() Client {
	return Client{"http://127.0.0.1:50021", &http.Client{Timeout: 120 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type Speaker struct {
	Name   string `json:"name"`
	Styles []struct {
		Name string `json:"name"`
		ID   int    `json:"id"`
		Type string `json:"type"`
	} `json:"styles"`
}

func (c Client) request(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// net/http includes the full query (the speaker notes) in URL errors.
		for _, reason := range []error{context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, reason) {
				return nil, reason
			}
		}
		return nil, fmt.Errorf("VOICEVOX %s: 通信に失敗しました", req.URL.Path)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VOICEVOX %s: HTTP %d", req.URL.Path, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c Client) Speakers(ctx context.Context) ([]Speaker, error) {
	data, err := c.request(ctx, "GET", "/speakers", nil)
	if err != nil {
		return nil, err
	}
	var list []Speaker
	err = json.Unmarshal(data, &list)
	return list, err
}

func (c Client) Synthesize(ctx context.Context, text string, style int, speed float64) ([]byte, error) {
	if speed <= 0 || math.IsNaN(speed) || math.IsInf(speed, 0) {
		return nil, fmt.Errorf("invalid speed")
	}
	speaker := "?speaker=" + strconv.Itoa(style)
	data, err := c.request(ctx, "POST", "/audio_query"+speaker+"&text="+url.QueryEscape(text), nil)
	if err != nil {
		return nil, err
	}
	var query map[string]json.RawMessage
	if err = json.Unmarshal(data, &query); err != nil {
		return nil, err
	}
	if query == nil {
		return nil, fmt.Errorf("empty audio query")
	}
	value, err := json.Marshal(speed)
	if err != nil {
		return nil, err
	}
	query["speedScale"] = value
	body, err := json.Marshal(query)
	if err != nil {
		return nil, err
	}
	wav, err := c.request(ctx, "POST", "/synthesis"+speaker, body)
	if err != nil {
		return nil, err
	}
	if len(wav) <= 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, fmt.Errorf("expected WAV from VOICEVOX")
	}
	return wav, nil
}
