package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"runtime"
	"slices"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"

	"netease-music-mygo/internal/netease"
)

// artwork is a cover, decoded and ready to draw, with what the player
// derives from it: its color, and a blurred copy to fill a backdrop.
type artwork struct {
	bmp       *ui.Bitmap // original full-size still; animation owns its own bitmap.
	backdrop  *ui.Bitmap
	tint      ui.Color // the cover's most vivid color
	palette   [4]ui.Color
	animation *coverAnimation
	motion    artworkClock
	failed    bool
	retryAt   time.Time
	failures  int
	used      time.Time // when it was last asked for
	size      int       // the bytes it keeps: its data, and the backdrop's pixels
}

// artCache loads covers on goroutines and keeps them, up to artLimit
// bytes: their pixels on the GPU while they show, and on the CPU only
// their data, which takes a fraction of the pixels. Its methods run on
// the main thread; post runs a function there.
type artCache struct {
	art map[string]*artwork
	// gone are the covers dropped, for as long as something else holds
	// them: Now Playing keeps the cover it shows, which comes back as it
	// was rather than loading again.
	gone          map[string]weak.Pointer[artwork]
	busy          map[string]bool
	sem           chan struct{}
	pending       []artRequest
	fetch         func(string) ([]byte, error)
	after         func(time.Duration, func())
	post          func(func())
	now           func() time.Time
	size          int // the bytes the covers in art keep
	limit         int
	thumbnailTint bool // the macOS notch's meters take their thumbnail's tint
}

// artLimit is how many bytes of covers the cache keeps. A cover keeps its
// data, some 50–100 KB for Now Playing's and a few for a row's, so this
// is thousands: going back to a page shows its covers as they were,
// however long ago it showed them, rather than loading them again.
const artLimit = 64 << 20

const artPendingLimit = 64

type artRequest struct {
	key, url string
	backdrop bool
	failures int
}

func newArtCache(post func(func())) *artCache {
	workers := 8
	if runtime.GOOS == "ios" {
		// Leave performance cores free for 120Hz scrolling and Metal encoding.
		workers = 3
	}
	return &artCache{art: map[string]*artwork{}, gone: map[string]weak.Pointer[artwork]{}, busy: map[string]bool{}, sem: make(chan struct{}, workers), post: post, now: time.Now, limit: artLimit,
		fetch: netease.Fetch, after: func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }}
}

// add keeps a cover, and drops those asked for least recently once the
// covers take more than the limit, down to three quarters of it, so that
// it sorts them seldom. Those showing were asked for last, and stay.
func (c *artCache) add(key string, a *artwork) {
	c.art[key] = a
	c.size += a.size
	if c.size <= c.limit {
		return
	}
	for key, p := range c.gone {
		if p.Value() == nil {
			delete(c.gone, key)
		}
	}
	keys := make([]string, 0, len(c.art))
	for key := range c.art {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y string) int { return c.art[x].used.Compare(c.art[y].used) })
	for _, key := range keys {
		if c.size <= c.limit*3/4 {
			break
		}
		a := c.art[key]
		delete(c.art, key)
		c.size -= a.size
		c.gone[key] = weak.Make(a)
	}
}

// get returns the cover at url, or nil while it loads.
func (c *artCache) get(url string, backdrop bool) *artwork {
	if url == "" {
		return nil
	}
	key := url
	if backdrop {
		key += "#backdrop"
	}
	now := c.now()
	failures := 0
	if a, ok := c.art[key]; ok {
		if !a.failed || now.Before(a.retryAt) {
			a.used = now
			return a
		}
		failures = a.failures
		delete(c.art, key)
		c.size -= a.size
	}
	if a := c.gone[key].Value(); a != nil {
		delete(c.gone, key)
		if !a.failed || now.Before(a.retryAt) {
			a.used = now
			c.add(key, a)
			return a
		}
		failures = max(failures, a.failures)
	}
	if c.busy[key] {
		// A queued cover asked for again is still visible. Put it ahead of
		// requests left behind by an earlier scroll position.
		for i, request := range c.pending {
			if request.key == key {
				c.pending = append(append(c.pending[:i], c.pending[i+1:]...), request)
				break
			}
		}
		return nil
	}
	c.busy[key] = true
	c.pending = append(c.pending, artRequest{key, url, backdrop, failures})
	if len(c.pending) > artPendingLimit {
		delete(c.busy, c.pending[0].key)
		c.pending = c.pending[1:]
	}
	c.startPending()
	return nil
}

// Only running requests own goroutines; newly visible covers go first.
func (c *artCache) startPending() {
	for len(c.pending) > 0 && len(c.sem) < cap(c.sem) {
		i := len(c.pending) - 1
		request := c.pending[i]
		c.pending = c.pending[:i]
		c.sem <- struct{}{}
		fetch := c.fetch
		go c.load(request, fetch)
	}
}

func (c *artCache) load(request artRequest, fetch func(string) ([]byte, error)) {
	key, url, backdrop := request.key, request.url, request.backdrop
	data, err := fetch(url)
	var bmp *ui.Bitmap
	var img image.Image
	if err == nil {
		if backdrop || c.thumbnailTint {
			bmp, img, err = decodeArt(data)
		} else {
			bmp, err = ui.DecodeBitmap(stillCover(data))
		}
	}
	size := len(data)
	var animation *coverAnimation
	if err == nil && backdrop {
		animation = decodeCoverAnimation(data)
	}
	var blurred *image.RGBA
	var tint ui.Color
	var palette [4]ui.Color
	if err == nil && img != nil {
		if backdrop {
			small48 := shrink(img, 48)
			tint = dominantColorFrom(small48, 2)
			palette = albumPaletteFrom(small48, 3, tint)
			blurred = blurImageFrom(small48)
		} else {
			tint = dominantColor(img)
		}
	}
	c.post(func() {
		<-c.sem
		defer c.startPending()
		delete(c.busy, key)
		if err != nil {
			failures := request.failures + 1
			delay := min(5*time.Second*time.Duration(1<<min(failures-1, 4)), time.Minute)
			c.add(key, &artwork{failed: true, used: c.now(), retryAt: c.now().Add(delay), failures: failures})
			// Wake an idle window once. Visible covers retry on that frame;
			// offscreen failures stay dormant until they are asked for again.
			c.after(delay, func() { c.post(func() {}) })
			return
		}
		a := &artwork{bmp: bmp, tint: tint, palette: palette, animation: animation, used: c.now(), size: size}
		if animation != nil {
			a.size += animation.memory
		}
		if blurred != nil {
			a.backdrop = ui.NewBitmap(blurred)
			a.size += len(blurred.Pix)
		}
		c.add(key, a)
		// Shown by the frame post draws, the cover drops its pixels,
		// which its data decodes again if they are needed.
		time.AfterFunc(artRelease, func() { mygo.RunOnMain(bmp.ReleasePixels) })
	})
}

// artRelease is how long a cover keeps its pixels once loaded: past the
// frame that first shows it, and the smaller copies it shows from there.
const artRelease = 2 * time.Second

// loadArt fetches the cover at url, as a bitmap to draw and an image to
// measure, with the bytes of its data.
func loadArt(url string) (*ui.Bitmap, image.Image, int, error) {
	b, err := netease.Fetch(url)
	if err != nil {
		return nil, nil, 0, err
	}
	bmp, img, err := decodeArt(b)
	return bmp, img, len(b), err
}

// decodeArt decodes a cover once as both a bitmap (keeping data to re-decode
// after ReleasePixels) and an image.Image for color/backdrop extraction.
func decodeArt(b []byte) (*ui.Bitmap, image.Image, error) {
	return ui.DecodeBitmapImage(stillCover(b))
}

func fetchImage(url string) (image.Image, error) {
	b, err := netease.Fetch(url)
	if err != nil {
		return nil, err
	}
	return decodeImage(b)
}

func decodeImage(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(stillCover(b)))
	return img, err
}

// stillCover returns the data of a cover that the decoders read. Some
// covers are animated WebP, whatever their name says, which they cannot:
// those show their first frame.
func stillCover(b []byte) []byte {
	if still := firstWebPFrame(b); still != nil {
		return still
	}
	return b
}

// firstWebPFrame returns the first frame of an animated WebP as a still
// WebP of its own, or nil if b is not one.
func firstWebPFrame(b []byte) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	chunk := func(b []byte) (name string, body, rest []byte, ok bool) {
		if len(b) < 8 {
			return "", nil, nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if n > len(b)-8 {
			return "", nil, nil, false
		}
		end := min(len(b), 8+n+n&1)
		return string(b[:4]), b[8 : 8+n], b[end:], true
	}
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
		return append(out, body...)
	}
	for rest := b[12:]; ; {
		name, body, next, ok := chunk(rest)
		if !ok {
			return nil
		}
		rest = next
		if name != "ANMF" || len(body) < 16 {
			continue
		}
		// A frame: where it sits, its size, how long it shows, then its
		// image as the chunks of a still WebP, its alpha first if any.
		w, h := body[6:9], body[9:12]
		frame := body[16:]
		var alpha []byte
		for len(frame) > 0 {
			name, _, after, ok := chunk(frame)
			if !ok {
				return nil
			}
			whole := frame[:len(frame)-len(after)]
			switch name {
			case "ALPH":
				alpha = whole
			case "VP8L":
				return riff(whole)
			case "VP8 ":
				if alpha == nil {
					return riff(whole)
				}
				// Alpha needs the extended header, which carries the size.
				vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 0x10, 0, 0, 0}
				vp8x = append(append(vp8x, w...), h...)
				return riff(vp8x, alpha, whole)
			}
			frame = after
		}
		return nil
	}
}

// shrink averages img down to n×n pixels without boxing per-pixel colors.
func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	bw, bh := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	if bw <= 0 || bh <= 0 || n <= 0 {
		return out
	}
	switch src := img.(type) {
	case *image.RGBA:
		pix, stride, minX, minY := src.Pix, src.Stride, b.Min.X, b.Min.Y
		for y := range n {
			y0, y1 := minY+y*bh/n, minY+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			rowOut := y * out.Stride
			for x := range n {
				x0, x1 := minX+x*bw/n, minX+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					row := (yy - src.Rect.Min.Y) * stride
					for xx := x0; xx < xEnd; xx += xStep {
						off := row + (xx-src.Rect.Min.X)*4
						r += uint32(pix[off])
						g += uint32(pix[off+1])
						bl += uint32(pix[off+2])
						cnt++
					}
				}
				o := rowOut + x*4
				out.Pix[o] = uint8(r / cnt)
				out.Pix[o+1] = uint8(g / cnt)
				out.Pix[o+2] = uint8(bl / cnt)
				out.Pix[o+3] = 255
			}
		}
		return out
	case *image.NRGBA:
		pix, stride, minX, minY := src.Pix, src.Stride, b.Min.X, b.Min.Y
		for y := range n {
			y0, y1 := minY+y*bh/n, minY+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			rowOut := y * out.Stride
			for x := range n {
				x0, x1 := minX+x*bw/n, minX+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					row := (yy - src.Rect.Min.Y) * stride
					for xx := x0; xx < xEnd; xx += xStep {
						off := row + (xx-src.Rect.Min.X)*4
						a := uint32(pix[off+3])
						r += uint32(pix[off]) * a / 255
						g += uint32(pix[off+1]) * a / 255
						bl += uint32(pix[off+2]) * a / 255
						cnt++
					}
				}
				o := rowOut + x*4
				out.Pix[o] = uint8(r / cnt)
				out.Pix[o+1] = uint8(g / cnt)
				out.Pix[o+2] = uint8(bl / cnt)
				out.Pix[o+3] = 255
			}
		}
		return out
	case *image.YCbCr:
		minX, minY := b.Min.X, b.Min.Y
		for y := range n {
			y0, y1 := minY+y*bh/n, minY+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			rowOut := y * out.Stride
			for x := range n {
				x0, x1 := minX+x*bw/n, minX+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					for xx := x0; xx < xEnd; xx += xStep {
						yi := src.YOffset(xx, yy)
						ci := src.COffset(xx, yy)
						rr, gg, bb := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
						r += uint32(rr)
						g += uint32(gg)
						bl += uint32(bb)
						cnt++
					}
				}
				o := rowOut + x*4
				out.Pix[o] = uint8(r / cnt)
				out.Pix[o+1] = uint8(g / cnt)
				out.Pix[o+2] = uint8(bl / cnt)
				out.Pix[o+3] = 255
			}
		}
		return out
	}
	for y := range n {
		y0, y1 := b.Min.Y+y*bh/n, b.Min.Y+(y+1)*bh/n
		yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
		rowOut := y * out.Stride
		for x := range n {
			x0, x1 := b.Min.X+x*bw/n, b.Min.X+(x+1)*bw/n
			xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
			var r, g, bl, cnt uint32
			for yy := y0; yy < yEnd; yy += yStep {
				for xx := x0; xx < xEnd; xx += xStep {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					r, g, bl, cnt = r+cr>>8, g+cg>>8, bl+cb>>8, cnt+1
				}
			}
			o := rowOut + x*4
			out.Pix[o] = uint8(r / cnt)
			out.Pix[o+1] = uint8(g / cnt)
			out.Pix[o+2] = uint8(bl / cnt)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// dominantColor returns the most vivid color that covers much of img: the
// hue that its saturated pixels share most, at their mean.
func dominantColor(img image.Image) ui.Color {
	return dominantColorFrom(shrink(img, 24), 1)
}

func dominantColorFrom(small *image.RGBA, step int) ui.Color {
	const buckets = 18
	var weight [buckets]float64
	var sum [buckets][3]float64
	var gray [3]float64
	b := small.Bounds()
	count := 0
	for y := 0; y < b.Dy(); y += step {
		row := y * small.Stride
		for x := 0; x < b.Dx(); x += step {
			i := row + x*4
			r, g, bl := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
			h, s, v := hsv(r, g, bl)
			gray[0], gray[1], gray[2] = gray[0]+r, gray[1]+g, gray[2]+bl
			count++
			w := s * s * v
			if s < 0.15 || v < 0.15 {
				continue
			}
			k := int(h/360*buckets) % buckets
			weight[k] += w
			sum[k][0], sum[k][1], sum[k][2] = sum[k][0]+r*w, sum[k][1]+g*w, sum[k][2]+bl*w
		}
	}
	best := 0
	for k := range weight {
		if weight[k] > weight[best] {
			best = k
		}
	}
	if weight[best] < 2 {
		n := float64(max(count, 1))
		return ui.RGB(uint8(gray[0]/n*255), uint8(gray[1]/n*255), uint8(gray[2]/n*255))
	}
	w := weight[best]
	return ui.RGB(uint8(sum[best][0]/w*255), uint8(sum[best][1]/w*255), uint8(sum[best][2]/w*255))
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = math.Mod((g-b)/d, 6) * 60
	case mx == g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// blurImage returns img shrunk and blurred, more saturated, to fill a
// backdrop behind what plays, scaled up as smooth as it is.
func blurImage(img image.Image) *image.RGBA {
	return blurImageFrom(shrink(img, 48))
}

func blurImageFrom(small *image.RGBA) *image.RGBA {
	const n = 48
	var px [n * n][3]float32
	for i := range px {
		r, g, b := float32(small.Pix[4*i]), float32(small.Pix[4*i+1]), float32(small.Pix[4*i+2])
		// More saturated, as light through colored glass.
		l := 0.3*r + 0.59*g + 0.11*b
		px[i] = [3]float32{l + (r-l)*1.5, l + (g-l)*1.5, l + (b-l)*1.5}
	}
	var tmp [n * n][3]float32
	for range 3 {
		boxBlur(px[:], tmp[:], n, 5)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		for c := range 3 {
			v := p[c]
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			out.Pix[4*i+c] = uint8(v)
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlur blurs px of n×n pixels by a box of radius r in O(n²) using a
// sliding sum, across then down, clamping at the edges.
func boxBlur(px, tmp [][3]float32, n, r int) {
	inv := float32(1) / float32(2*r+1)
	for y := range n {
		row := y * n
		first, last := px[row], px[row+n-1]
		var s [3]float32
		s[0], s[1], s[2] = first[0]*float32(r+1), first[1]*float32(r+1), first[2]*float32(r+1)
		for k := 1; k <= r; k++ {
			p := px[row+min(k, n-1)]
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
		}
		for x := range n {
			tmp[row+x] = [3]float32{s[0] * inv, s[1] * inv, s[2] * inv}
			add := last
			if x+r+1 < n {
				add = px[row+x+r+1]
			}
			sub := first
			if x-r > 0 {
				sub = px[row+x-r]
			}
			s[0] += add[0] - sub[0]
			s[1] += add[1] - sub[1]
			s[2] += add[2] - sub[2]
		}
	}
	for x := range n {
		first, last := tmp[x], tmp[(n-1)*n+x]
		var s [3]float32
		s[0], s[1], s[2] = first[0]*float32(r+1), first[1]*float32(r+1), first[2]*float32(r+1)
		for k := 1; k <= r; k++ {
			p := tmp[min(k, n-1)*n+x]
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
		}
		for y := range n {
			px[y*n+x] = [3]float32{s[0] * inv, s[1] * inv, s[2] * inv}
			add := last
			if y+r+1 < n {
				add = tmp[(y+r+1)*n+x]
			}
			sub := first
			if y-r > 0 {
				sub = tmp[(y-r)*n+x]
			}
			s[0] += add[0] - sub[0]
			s[1] += add[1] - sub[1]
			s[2] += add[2] - sub[2]
		}
	}
}
