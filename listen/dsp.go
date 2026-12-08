// Package listen checks recordings of the piano against the files it
// played (docs/LISTEN.md): the recording is lined up with the file's notes,
// then each note is measured where the file says it is (score-informed: no
// transcriber), at its own harmonics: did it sound, when, how loud, and
// when it stopped.
package listen

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/cmplx"
	"os/exec"
	"runtime"
	"sync"
)

// Audio is analysed at this rate, mono: enough for a piano's harmonics up
// to 9 kHz, and light for the Pi.
const (
	SampleRate = 22050
	fftSize    = 2048 // 93 ms: resolves the low bass's partials
	hop        = 256  // 11.6 ms between frames
	lowKey     = 21   // A0
	keys       = 88
	maxFreq    = 9000.0
)

// FrameSec is the time between frames; winCenter, where in a frame's
// window its time is (the middle: an attack shows most there).
const (
	FrameSec  = float64(hop) / SampleRate
	winCenter = float64(fftSize/2) / SampleRate
)

// Decode reads any audio or video file FFmpeg can open, as mono samples at
// SampleRate.
func Decode(ctx context.Context, path string) ([]float32, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", path, "-vn", "-ac", "1", "-ar", fmt.Sprint(SampleRate), "-f", "f32le", "-")
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("decoding the recording: %s", firstLine(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("decoding the recording: %w", err)
	}
	n := len(out) / 4
	s := make([]float32, n)
	for i := range s {
		b := out[4*i : 4*i+4]
		s[i] = math.Float32frombits(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24)
	}
	return s, nil
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' || c == '\r' {
			return s[:i]
		}
	}
	return s
}

// fft is an in-place radix-2 transform of a power-of-two length.
type fft struct {
	n   int
	rev []int
	tw  []complex128
}

func newFFT(n int) *fft {
	f := &fft{n: n, rev: make([]int, n), tw: make([]complex128, n/2)}
	bits := 0
	for 1<<bits < n {
		bits++
	}
	for i := range n {
		r := 0
		for b := range bits {
			if i&(1<<b) != 0 {
				r |= 1 << (bits - 1 - b)
			}
		}
		f.rev[i] = r
	}
	for i := range f.tw {
		f.tw[i] = cmplx.Exp(complex(0, -2*math.Pi*float64(i)/float64(n)))
	}
	return f
}

func (f *fft) transform(x []complex128) {
	n := f.n
	for i, r := range f.rev {
		if i < r {
			x[i], x[r] = x[r], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half, step := size/2, n/size
		for start := 0; start < n; start += size {
			for k := 0; k < half; k++ {
				t := f.tw[k*step] * x[start+k+half]
				x[start+k+half] = x[start+k] - t
				x[start+k] += t
			}
		}
	}
}

// keyBins lists, for each of the 88 keys, the FFT bins around its first
// six partials (a little stretched, as a piano's are) below maxFreq.
func keyBins() [][]int {
	binHz := float64(SampleRate) / fftSize
	out := make([][]int, keys)
	for k := range keys {
		f0 := 440 * math.Pow(2, float64(k+lowKey-69)/12)
		seen := map[int]bool{}
		for h := 1; h <= 6; h++ {
			f := float64(h) * f0 * math.Sqrt(1+0.0004*float64(h*h))
			if f > maxFreq {
				break
			}
			c := f / binHz
			half := math.Max(1, c*0.012)
			for b := int(math.Floor(c - half)); b <= int(math.Ceil(c+half)); b++ {
				if b > 0 && b < fftSize/2 && !seen[b] {
					seen[b] = true
					out[k] = append(out[k], b)
				}
			}
		}
	}
	return out
}

// Spectrum is a recording as frames of energy: for each frame, each key's
// energy at its partials (dB) and the whole frame's (dB).
type Spectrum struct {
	Key   [][keys]float32 // dB
	Total []float32       // dB
}

// Frames is how many frames the spectrum holds.
func (s *Spectrum) Frames() int { return len(s.Total) }

// Analyse works out a recording's spectrum, on every core but one.
func Analyse(samples []float32) *Spectrum {
	n := 0
	if len(samples) >= fftSize {
		n = 1 + (len(samples)-fftSize)/hop
	}
	sp := &Spectrum{Key: make([][keys]float32, n), Total: make([]float32, n)}
	bins := keyBins()
	win := make([]float64, fftSize)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1))
	}
	workers := max(1, runtime.NumCPU()-1)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			f := newFFT(fftSize)
			x := make([]complex128, fftSize)
			pow := make([]float64, fftSize/2)
			for fr := w; fr < n; fr += workers {
				off := fr * hop
				for i := range fftSize {
					x[i] = complex(float64(samples[off+i])*win[i], 0)
				}
				f.transform(x)
				tot := 0.0
				for b := range pow {
					re, im := real(x[b]), imag(x[b])
					pow[b] = re*re + im*im
					tot += pow[b]
				}
				for k := range keys {
					e := 0.0
					for _, b := range bins[k] {
						e += pow[b]
					}
					sp.Key[fr][k] = float32(db(e))
				}
				sp.Total[fr] = float32(db(tot))
			}
		}(w)
	}
	wg.Wait()
	return sp
}

func db(x float64) float64 { return 10 * math.Log10(x+1e-12) }

// onsets is the recording's attack strength in each frame: how much the
// keys' energies rise from the frame before, the rises summed.
func (s *Spectrum) onsets() []float64 {
	out := make([]float64, s.Frames())
	for f := 1; f < len(out); f++ {
		sum := 0.0
		for k := range keys {
			if d := float64(s.Key[f][k] - s.Key[f-1][k]); d > 0 {
				sum += d
			}
		}
		out[f] = sum
	}
	return out
}

// correlate returns, for each lag in [lo, hi], the sum over i of
// a[i]·b[i+lag], computed through the FFT.
func correlate(a, b []float64, lo, hi int) []float64 {
	n := 1
	for n < len(a)+len(b) {
		n <<= 1
	}
	f := newFFT(n)
	x := make([]complex128, n)
	y := make([]complex128, n)
	for i, v := range a {
		x[i] = complex(v, 0)
	}
	for i, v := range b {
		y[i] = complex(v, 0)
	}
	f.transform(x)
	f.transform(y)
	for i := range x {
		x[i] = cmplx.Conj(x[i]) * y[i]
	}
	// The inverse, through the forward transform of the conjugate.
	for i := range x {
		x[i] = cmplx.Conj(x[i])
	}
	f.transform(x)
	out := make([]float64, hi-lo+1)
	for lag := lo; lag <= hi; lag++ {
		i := lag
		if i < 0 {
			i += n
		}
		if i >= 0 && i < n {
			out[lag-lo] = real(x[i]) / float64(n)
		}
	}
	return out
}
