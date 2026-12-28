//go:build windows

// Package ocr reads text with the OCR engine built into Windows 10/11 (Windows.Media.Ocr, via WinRT).
// All WinRT calls run on one locked OS thread; Read sends work to it.
package ocr

import (
	"errors"
	"image"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	combase  = syscall.NewLazyDLL("combase.dll")
	pRoInit  = combase.NewProc("RoInitialize")
	pRoFact  = combase.NewProc("RoGetActivationFactory")
	pStrNew  = combase.NewProc("WindowsCreateString")
	pStrDel  = combase.NewProc("WindowsDeleteString")
	pStrRead = combase.NewProc("WindowsGetStringRawBuffer")
)

type guid struct {
	D1     uint32
	D2, D3 uint16
	D4     [8]byte
}

func mustGUID(s string) guid {
	s = strings.Trim(s, "{}")
	var g guid
	hex := func(t string) uint64 {
		var v uint64
		for _, c := range t {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= uint64(c - '0')
			case c >= 'a' && c <= 'f':
				v |= uint64(c-'a') + 10
			case c >= 'A' && c <= 'F':
				v |= uint64(c-'A') + 10
			}
		}
		return v
	}
	p := strings.Split(s, "-")
	g.D1 = uint32(hex(p[0]))
	g.D2 = uint16(hex(p[1]))
	g.D3 = uint16(hex(p[2]))
	tail := p[3] + p[4]
	for i := 0; i < 8; i++ {
		g.D4[i] = byte(hex(tail[i*2 : i*2+2]))
	}
	return g
}

var (
	iidOcrEngineStatics   = mustGUID("{5BFFA85A-3384-3540-9940-699120D428A8}")
	iidSoftwareBitmapStat = mustGUID("{DF0385DB-672F-4A9D-806E-C2442F343E86}")
	iidBufferFactory      = mustGUID("{71AF914D-C10F-484B-BC50-14BC623B3A27}")
	iidBufferByteAccess   = mustGUID("{905A0FEF-BC53-11DF-8C49-001E4FC686DA}")
	iidAsyncInfo          = mustGUID("{00000036-0000-0000-C000-000000000046}")
)

// comCall calls method #idx of a COM/WinRT interface.
func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func queryInterface(obj uintptr, iid *guid) uintptr {
	var out uintptr
	comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out
}

func hstring(s string) uintptr {
	u, _ := syscall.UTF16FromString(s)
	var h uintptr
	pStrNew.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h
}

func readHstring(h uintptr) string {
	if h == 0 {
		return ""
	}
	var n uint32
	p, _, _ := pStrRead.Call(h, uintptr(unsafe.Pointer(&n)))
	s := ""
	if p != 0 && n > 0 {
		s = syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
	}
	pStrDel.Call(h)
	return s
}

func factory(class string, iid *guid) (uintptr, error) {
	h := hstring(class)
	defer pStrDel.Call(h)
	var f uintptr
	if hr, _, _ := pRoFact.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&f))); int32(hr) < 0 || f == 0 {
		return 0, errors.New("WinRT class unavailable: " + class)
	}
	return f, nil
}

// Line is one recognized line of text and its box (in the image that was read).
type Line struct {
	Text       string
	X, Y, W, H float32
}

type job struct {
	img  *image.RGBA
	done chan []Line
}

var (
	jobs      = make(chan job)
	available = false
	initErr   error
)

// Available reports whether Windows OCR could be started.
func Available() bool { return available }

// Start launches the OCR worker. Call once at startup.
func Start() error {
	ready := make(chan struct{})
	go worker(ready)
	<-ready
	return initErr
}

func worker(ready chan struct{}) {
	runtime.LockOSThread()
	pRoInit.Call(1) // multithreaded apartment
	engineF, err1 := factory("Windows.Media.Ocr.OcrEngine", &iidOcrEngineStatics)
	bitmapF, err2 := factory("Windows.Graphics.Imaging.SoftwareBitmap", &iidSoftwareBitmapStat)
	bufferF, err3 := factory("Windows.Storage.Streams.Buffer", &iidBufferFactory)
	var engine uintptr
	if err1 == nil {
		comCall(engineF, 10, uintptr(unsafe.Pointer(&engine))) // TryCreateFromUserProfileLanguages
	}
	initErr = errors.Join(err1, err2, err3)
	if initErr == nil && engine == 0 {
		initErr = errors.New("no OCR language installed in Windows")
	}
	available = initErr == nil
	close(ready)
	for j := range jobs {
		if !available {
			j.done <- nil
			continue
		}
		j.done <- recognize(engine, bitmapF, bufferF, j.img)
	}
}

func recognize(engine, bitmapF, bufferF uintptr, img *image.RGBA) []Line {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	size := w * h * 4
	var buf uintptr
	comCall(bufferF, 6, uintptr(size), uintptr(unsafe.Pointer(&buf))) // Create(capacity)
	if buf == 0 {
		return nil
	}
	defer release(buf)
	acc := queryInterface(buf, &iidBufferByteAccess)
	if acc == 0 {
		return nil
	}
	var dst uintptr
	comCall(acc, 3, uintptr(unsafe.Pointer(&dst))) // IBufferByteAccess::Buffer
	release(acc)
	out := unsafe.Slice((*byte)(unsafe.Pointer(dst)), size)
	for i := 0; i < size; i += 4 { // RGBA -> BGRA
		out[i], out[i+1], out[i+2], out[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], 255
	}
	comCall(buf, 8, uintptr(size)) // put_Length

	var bmp uintptr
	comCall(bitmapF, 10, buf, 87, uintptr(w), uintptr(h), 1, uintptr(unsafe.Pointer(&bmp))) // CreateCopyWithAlphaFromBuffer(BGRA8, straight)
	if bmp == 0 {
		return nil
	}
	defer release(bmp)

	var op uintptr
	comCall(engine, 6, bmp, uintptr(unsafe.Pointer(&op))) // RecognizeAsync
	if op == 0 {
		return nil
	}
	defer release(op)
	info := queryInterface(op, &iidAsyncInfo)
	if info == 0 {
		return nil
	}
	defer release(info)
	deadline := time.Now().Add(5 * time.Second)
	var status int32
	for {
		comCall(info, 7, uintptr(unsafe.Pointer(&status))) // get_Status
		if status != 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if status != 1 { // Completed
		return nil
	}
	var result uintptr
	comCall(op, 8, uintptr(unsafe.Pointer(&result))) // GetResults
	if result == 0 {
		return nil
	}
	defer release(result)

	var lines uintptr
	comCall(result, 6, uintptr(unsafe.Pointer(&lines))) // get_Lines
	if lines == 0 {
		return nil
	}
	defer release(lines)
	var n uint32
	comCall(lines, 7, uintptr(unsafe.Pointer(&n))) // IVectorView::get_Size
	res := make([]Line, 0, n)
	for i := uint32(0); i < n; i++ {
		var line uintptr
		comCall(lines, 6, uintptr(i), uintptr(unsafe.Pointer(&line))) // GetAt
		if line == 0 {
			continue
		}
		var hs uintptr
		comCall(line, 7, uintptr(unsafe.Pointer(&hs))) // IOcrLine::get_Text
		l := Line{Text: readHstring(hs)}
		var words uintptr
		comCall(line, 6, uintptr(unsafe.Pointer(&words))) // get_Words
		if words != 0 {
			var wn uint32
			comCall(words, 7, uintptr(unsafe.Pointer(&wn)))
			for k := uint32(0); k < wn; k++ {
				var word uintptr
				comCall(words, 6, uintptr(k), uintptr(unsafe.Pointer(&word)))
				if word == 0 {
					continue
				}
				var r [4]float32
				comCall(word, 6, uintptr(unsafe.Pointer(&r))) // get_BoundingRect
				if k == 0 {
					l.X, l.Y, l.H = r[0], r[1], r[3]
				}
				l.W = r[0] + r[2] - l.X
				release(word)
			}
			release(words)
		}
		release(line)
		res = append(res, l)
	}
	return res
}

// Read OCRs an image (scale > 1 upscales first, which helps small game text).
func Read(img *image.RGBA, scale int) []Line {
	if !available || img == nil {
		return nil
	}
	if scale > 1 {
		img = upscale(img, scale)
	}
	if b := img.Bounds(); b.Dx() < 40 || b.Dy() < 40 { // Windows OCR ignores tiny images
		img = pad(img, 40)
	}
	j := job{img: img, done: make(chan []Line, 1)}
	jobs <- j
	lines := <-j.done
	if scale > 1 {
		for i := range lines {
			f := float32(scale)
			lines[i].X, lines[i].Y, lines[i].W, lines[i].H = lines[i].X/f, lines[i].Y/f, lines[i].W/f, lines[i].H/f
		}
	}
	return lines
}

// Text OCRs an image and returns all lines joined by newlines.
func Text(img *image.RGBA, scale int) string {
	var sb strings.Builder
	for i, l := range Read(img, scale) {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(l.Text)
	}
	return sb.String()
}

var numRe = regexp.MustCompile(`\d[\d,.]{2,}`)

// Number returns the largest number in the image (commas/dots allowed), 0 if none.
func Number(img *image.RGBA, scale int) int64 {
	t := strings.NewReplacer("O", "0", "o", "0", "l", "1", "I", "1").Replace(Text(img, scale))
	var best int64
	for _, m := range numRe.FindAllString(t, -1) {
		var v int64
		for _, c := range m {
			if c >= '0' && c <= '9' {
				v = v*10 + int64(c-'0')
			}
		}
		if v > best {
			best = v
		}
	}
	return best
}

func upscale(src *image.RGBA, s int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx()*s, b.Dy()*s))
	for y := 0; y < dst.Rect.Dy(); y++ {
		sy := y / s
		for x := 0; x < dst.Rect.Dx(); x++ {
			si := sy*src.Stride + (x/s)*4
			di := y*dst.Stride + x*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

func pad(src *image.RGBA, min int) *image.RGBA {
	b := src.Bounds()
	w, h := max(b.Dx(), min), max(b.Dy(), min)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < b.Dy(); y++ {
		copy(dst.Pix[y*dst.Stride:], src.Pix[y*src.Stride:y*src.Stride+b.Dx()*4])
	}
	return dst
}
