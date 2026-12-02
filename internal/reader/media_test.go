package reader

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// refHexData is hexData as it was, decoding a digit at a time with a
// switch: the reference that TestHexData and FuzzHexData compare it with.
func refHexData(data []byte, out *[]byte, keep int64, half *byte, odd *bool) (n int64, cut bool) {
	val := func(c byte) (byte, bool) {
		switch {
		case c >= '0' && c <= '9':
			return c - '0', true
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10, true
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	for _, c := range data {
		v, ok := val(c)
		if !ok {
			continue
		}
		if !*odd {
			*half, *odd = v, true
			continue
		}
		*odd = false
		n++
		if int64(len(*out)) < keep {
			*out = append(*out, *half<<4|v)
		} else {
			cut = true
		}
	}
	return n, cut
}

// sameHex reports where hexData, given data in the pieces that cuts
// (offsets into data) make, first gives a count, a cut, kept bytes or a
// state that refHexData does not.
func sameHex(data []byte, cuts []int, keep int64, prefix int, half byte, odd bool) string {
	out1, out2 := make([]byte, prefix), make([]byte, prefix)
	h1, h2, o1, o2 := half, half, odd, odd
	from := 0
	for i, to := range append(cuts, len(data)) {
		to = min(max(to, from), len(data))
		n1, c1 := refHexData(data[from:to], &out1, keep, &h1, &o1)
		n2, c2 := hexData(data[from:to], &out2, keep, &h2, &o2)
		if n1 != n2 || c1 != c2 || h1 != h2 || o1 != o2 || !bytes.Equal(out1, out2) {
			return fmt.Sprintf("piece %d [%d:%d]: n %d cut %v half %x odd %v kept %d, want n %d cut %v half %x odd %v kept %d (equal %v)",
				i, from, to, n2, c2, h2, o2, len(out2), n1, c1, h1, o1, len(out1), bytes.Equal(out1, out2))
		}
		from = to
	}
	return ""
}

func TestHexData(t *testing.T) {
	const digits = "0123456789abcdefABCDEF"
	junk := []byte(" \t\r\n\x00\xff-gGxzZ;?{}\\'")
	rng := rand.New(rand.NewPCG(1, 2))
	gen := func(n int, junkRate float64) []byte {
		var b []byte
		for len(b) < n {
			if rng.Float64() < junkRate {
				b = append(b, junk[rng.IntN(len(junk))])
			} else {
				b = append(b, digits[rng.IntN(len(digits))])
			}
		}
		return b
	}
	// Edge cases, whole and cut at every offset.
	for _, src := range []string{
		"", "a", "ab", "abc", "abcd", "a b", " ab", "ab ", "a  b c", "zz", "g", "0g1", "0 1 2",
		"FFff00", "f\x00f", "\xff\xfe", "1-2-3-4-5", "a\nb\rc\td", "x0y1z2",
	} {
		for keep := int64(-1); keep <= 4; keep++ {
			for _, prefix := range []int{0, 1, 3} {
				for _, odd := range []bool{false, true} {
					for c1 := 0; c1 <= len(src); c1++ {
						for c2 := c1; c2 <= len(src); c2++ {
							if msg := sameHex([]byte(src), []int{c1, c2}, keep, prefix, 0xA, odd); msg != "" {
								t.Fatalf("%q cut at %d, %d, keep %d, %d kept before, odd %v: %s", src, c1, c2, keep, prefix, odd, msg)
							}
						}
					}
				}
			}
		}
	}
	// Random data, cut in random pieces, with the room running out
	// anywhere.
	for i := range 20000 {
		size := rng.IntN(300)
		if i%100 == 0 {
			size = rng.IntN(20000)
		}
		junkRate := []float64{0, 0, 0.01, 0.1, 0.5, 0.9, 1}[rng.IntN(7)]
		data := gen(size, junkRate)
		var cuts []int
		for range rng.IntN(6) {
			cuts = append(cuts, rng.IntN(size+1))
		}
		slices.Sort(cuts)
		keep := int64(rng.IntN(size/2 + 3))
		if rng.IntN(4) == 0 {
			keep = 1 << 40
		}
		prefix := rng.IntN(4)
		half, odd := byte(rng.IntN(16)), rng.IntN(2) == 0
		if msg := sameHex(data, cuts, keep, prefix, half, odd); msg != "" {
			t.Fatalf("case %d: %q cuts %v keep %d prefix %d half %x odd %v: %s", i, data, cuts, keep, prefix, half, odd, msg)
		}
	}
}

func FuzzHexData(f *testing.F) {
	f.Add([]byte("0a1B 2c\x003"), uint16(3), uint16(5), uint8(2), uint8(0x11))
	f.Add([]byte("abc"), uint16(1), uint16(1), uint8(0), uint8(0))
	f.Fuzz(func(t *testing.T, data []byte, cut1, cut2 uint16, keep, state uint8) {
		cuts := []int{int(cut1) % (len(data) + 1), int(cut2) % (len(data) + 1)}
		slices.Sort(cuts)
		if msg := sameHex(data, cuts, int64(keep)-1, int(state>>5), state&0xF, state&0x10 != 0); msg != "" {
			t.Fatal(msg)
		}
	})
}
