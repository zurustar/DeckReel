package voicevox

import (
	"context"
	"encoding/binary"
	"os"
	"testing"
)

func TestLocal(t *testing.T) {
	if os.Getenv("DECKREEL_VOICEVOX") != "1" {
		t.Skip("requires running engine")
	}
	c := Local()
	ctx := context.Background()
	list, err := c.Speakers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		for _, style := range s.Styles {
			if style.ID != 3 {
				continue
			}
			wav, err := c.Synthesize(ctx, "スライドの読み上げテストです。", style.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			t.Log(len(list), s.Name, style.Name, len(wav), binary.LittleEndian.Uint32(wav[24:28]))
			return
		}
	}
	t.Fatal("style 3 unavailable")
}
