//go:build arm64

package app

/*
#cgo LDFLAGS: -framework CoreFoundation -framework CoreGraphics -framework ImageIO -framework UniformTypeIdentifiers
#include <CoreFoundation/CoreFoundation.h>
#include <CoreGraphics/CoreGraphics.h>
#include <ImageIO/ImageIO.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>

static CFURLRef fileURL(const char *path) {
 return CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8*)path, strlen(path), false);
}
static CGPDFDocumentRef openPDF(const char *path) {
 CFURLRef url = fileURL(path);
 if (!url) return NULL;
 CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL(url);
 CFRelease(url);
 return doc;
}
static bool savePage(CGPDFDocumentRef doc, int index, const char *path, int width, int height) {
 CGPDFPageRef page = CGPDFDocumentGetPage(doc,index);
 if (!page) return false;
 CGRect box = CGPDFPageGetBoxRect(page,kCGPDFMediaBox);
 if (CGRectIsEmpty(box)) return false;
 CGSize size = box.size;
 if (CGPDFPageGetRotationAngle(page)%180) size = CGSizeMake(size.height,size.width);
 double scale = fmin(width/size.width,height/size.height);
 CGRect target = CGRectMake(0,0,round(size.width*scale),round(size.height*scale));
 CGColorSpaceRef rgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
 CGContextRef ctx = CGBitmapContextCreate(NULL,target.size.width,target.size.height,8,0,rgb,kCGImageAlphaNoneSkipLast);
 CGColorSpaceRelease(rgb);
 if (!ctx) return false;
 CGContextSetRGBFillColor(ctx,1,1,1,1);
 CGContextFillRect(ctx,target);
 CGContextScaleCTM(ctx,target.size.width/size.width,target.size.height/size.height);
 CGRect natural = CGRectMake(0,0,size.width,size.height);
 CGContextConcatCTM(ctx,CGPDFPageGetDrawingTransform(page,kCGPDFMediaBox,natural,0,true));
 CGContextDrawPDFPage(ctx,page);
 CGImageRef image = CGBitmapContextCreateImage(ctx);
 CGContextRelease(ctx);
 if (!image) return false;
 CFURLRef url = fileURL(path);
 CGImageDestinationRef dest = url ? CGImageDestinationCreateWithURL(url,CFSTR("public.png"),1,NULL) : NULL;
 if (url) CFRelease(url);
 bool ok = false;
 if (dest) {
  CGImageDestinationAddImage(dest,image,NULL);
  ok = CGImageDestinationFinalize(dest);
  CFRelease(dest);
 }
 CGImageRelease(image);
 return ok;
}
*/
import "C"

import (
	"context"
	"deckreel/internal/pptx"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"
)

func publishNew(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_EXCL) }

// Replaced in tests to observe the files that exist when PowerPoint is called.
var osascript = "/usr/bin/osascript"

func command(ctx context.Context, dir, program string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, program, args...)
	c.Dir = dir
	return c
}

// Only address the uniquely named copy. The active presentation may change at any time.
const exportScript = `on run argv
 set src to POSIX file (item 1 of argv)
 set dst to POSIX file (item 2 of argv)
 set deckName to item 3 of argv
 tell application "Microsoft PowerPoint"
  with timeout of 540 seconds
   open src
   set deck to presentation deckName
   try
    save deck in dst as save as PDF
   on error msg number n
    close deck saving no
    error msg number n
   end try
   close deck saving no
  end timeout
 end tell
end run`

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
	slides, err := pptx.Read(src)
	if err != nil {
		return err
	}
	// PowerPoint is sandboxed. osascript can hand it access to a file that
	// exists, but a missing destination makes PowerPoint ask the user to grant
	// access to the folder, which blocks unattended runs.
	pdf := filepath.Join(dir, "slides.pdf")
	placeholder, err := os.OpenFile(pdf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := placeholder.Close(); err != nil {
		return err
	}
	out, err := command(ctx, dir, osascript, "-e", exportScript, src, pdf, filepath.Base(src)).CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("PowerPoint の PDF 出力に失敗しました (%w) %s", err, out)
	}
	return renderPDF(ctx, dir, pdf, slides, width, height)
}

func renderPDF(ctx context.Context, dir, pdf string, slides []pptx.Slide, width, height int) error {
	path := C.CString(pdf)
	defer C.free(unsafe.Pointer(path))
	doc := C.openPDF(path)
	if doc == 0 {
		return fmt.Errorf("PDF を開けません")
	}
	defer C.CGPDFDocumentRelease(doc)
	visible := 0
	for _, s := range slides {
		if !s.Hidden {
			visible++
		}
	}
	count := int(C.CGPDFDocumentGetNumberOfPages(doc))
	if count != visible && count != len(slides) {
		return fmt.Errorf("PDF のページ数とスライド数が一致しません")
	}
	page := 0
	for _, s := range slides {
		if err := ctx.Err(); err != nil {
			return err
		}
		if count == len(slides) || !s.Hidden {
			page++
		}
		if s.Hidden {
			continue
		}
		dst := C.CString(filepath.Join(dir, fmt.Sprintf("%d.png", s.Position)))
		ok := C.savePage(doc, C.int(page), dst, C.int(width), C.int(height))
		C.free(unsafe.Pointer(dst))
		if !ok {
			return fmt.Errorf("スライド %d の画像出力に失敗しました", s.Position)
		}
	}
	return nil
}
