package app

import (
	"context"
	"io"
	"os"
	"time"
)

// PowerPoint can reuse an open presentation even when asked for a read-only,
// untitled copy. Both platforms must open and close only our private file.
func render(ctx context.Context, dir, input string, width, height int) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	copyFile, err := os.CreateTemp(dir, "DeckReel-*.pptx")
	if err != nil {
		return err
	}
	src := copyFile.Name()
	defer os.Remove(src)
	original, err := os.Open(input)
	if err != nil {
		copyFile.Close()
		return err
	}
	_, err = io.Copy(copyFile, original)
	original.Close()
	closeErr := copyFile.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return renderCopy(ctx, dir, src, width, height)
}
