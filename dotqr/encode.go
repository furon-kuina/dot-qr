package dotqr

import (
	"bytes"
	"fmt"
	"sort"

	"rsc.io/qr/coding"
	"rsc.io/qr/gf256"
)

// EncodeRequest is the input to Encode.
type EncodeRequest struct {
	URL      string  `json:"url"`
	Target   [][]int `json:"target"`
	Version  int     `json:"version"`
	Mask     int     `json:"mask"`
	Rotation int     `json:"rotation"`
}

// EncodeResult is the output of Encode.
type EncodeResult struct {
	QR         string       `json:"qr"`
	ControlMap string       `json:"controlMap"`
	Stats      ControlStats `json:"stats"`
	Error      string       `json:"error,omitempty"`
}

// ControlStats reports pixel control statistics.
type ControlStats struct {
	TotalDataCheckModules int     `json:"totalDataCheckModules"`
	Matched               int     `json:"matched"`
	Unmatched             int     `json:"unmatched"`
	MatchRate             float64 `json:"matchRate"`
}

// pixInfo holds per-pixel info for data/check modules.
type pixInfo struct {
	X, Y     int
	Pix      coding.Pixel
	Targ     byte
	Contrast int
	HardZero bool
	Block    *BitBlock
	Bit      uint
}

type pixOrder struct {
	Off      int
	Priority int
}

type byPriority []pixOrder

func (x byPriority) Len() int           { return len(x) }
func (x byPriority) Swap(i, j int)      { x[i], x[j] = x[j], x[i] }
func (x byPriority) Less(i, j int) bool { return x[i].Priority > x[j].Priority }

func errorResult(msg string) *EncodeResult {
	return &EncodeResult{Error: msg}
}

// Encode generates a QR code with embedded pixel art.
// If Mask is -1, tries all 8 masks and picks the best match rate.
func Encode(req *EncodeRequest) *EncodeResult {
	if req.URL == "" {
		return errorResult("URL is required")
	}
	if req.Version < 1 || req.Version > 8 {
		return errorResult("version must be 1-8")
	}
	if req.Mask < -1 || req.Mask > 7 {
		return errorResult("mask must be -1 (auto) or 0-7")
	}

	if req.Mask == -1 {
		return encodeBestMask(req)
	}
	return encodeSingle(req)
}

func encodeBestMask(req *EncodeRequest) *EncodeResult {
	var best *EncodeResult
	for mask := 0; mask < 8; mask++ {
		r := &EncodeRequest{
			URL:      req.URL,
			Target:   req.Target,
			Version:  req.Version,
			Mask:     mask,
			Rotation: req.Rotation,
		}
		result := encodeSingle(r)
		if result.Error != "" {
			continue
		}
		if best == nil || result.Stats.MatchRate > best.Stats.MatchRate {
			best = result
		}
	}
	if best == nil {
		return errorResult("all masks failed")
	}
	return best
}

func encodeSingle(req *EncodeRequest) *EncodeResult {
	version := coding.Version(req.Version)
	mask := coding.Mask(req.Mask)

	p, err := coding.NewPlan(version, coding.L, mask)
	if err != nil {
		return errorResult(fmt.Sprintf("NewPlan: %v", err))
	}

	qrSize := 17 + 4*req.Version
	targ := ParseMatrix(req.Target, qrSize)

	// Rotate the plan's pixel grid (not the target).
	rotatePlan(p, req.Rotation)

	// QR parameters.
	nd := p.DataBytes / p.Blocks
	nc := p.CheckBytes / p.Blocks
	extra := p.DataBytes - nd*p.Blocks
	rs := gf256.NewRSEncoder(coding.Field, nc)

	// Build pixel info indexed by data/check bit offset.
	pixByOff := make([]pixInfo, (p.DataBytes+p.CheckBytes)*8)
	expect := make([][]bool, len(p.Pixel))
	for y, row := range p.Pixel {
		expect[y] = make([]bool, len(row))
		for x, pix := range row {
			expect[y][x] = pix&coding.Black != 0
			if r := pix.Role(); r == coding.Data || r == coding.Check {
				targVal, contrast := targ.Lookup(x, y)
				pixByOff[pix.Offset()] = pixInfo{
					X: x, Y: y, Pix: pix,
					Targ: targVal, Contrast: contrast,
				}
			}
		}
	}

	// Retry loop for numeric overflow.
	const maxRetries = 100
	for retry := 0; retry < maxRetries; retry++ {
		result := encodeAttempt(p, req.URL, pixByOff, expect, nd, nc, extra, rs, targ)
		if result != nil {
			return result
		}
		// encodeAttempt returns nil when HardZero was set and we need to retry.
	}
	return errorResult("exceeded max retries for numeric overflow")
}

// encodeAttempt runs one pass of the encoding algorithm.
// Returns nil if a HardZero retry is needed.
func encodeAttempt(
	p *coding.Plan,
	urlStr string,
	pixByOff []pixInfo,
	expect [][]bool,
	nd, nc, extra int,
	rs *gf256.RSEncoder,
	targ *Target,
) *EncodeResult {
	url := urlStr + "#"
	var b coding.Bits
	coding.String(url).Encode(&b, p.Version)
	coding.Num("").Encode(&b, p.Version)
	bbit := b.Bits()
	dbit := p.DataBytes*8 - bbit
	if dbit < 0 {
		return errorResult("URL too long for this QR version")
	}

	num := make([]byte, dbit/10*3)
	for i := range num {
		num[i] = '0'
	}
	b.Pad(dbit)
	b.Reset()
	coding.String(url).Encode(&b, p.Version)
	coding.Num(num).Encode(&b, p.Version)
	b.AddCheckBytes(p.Version, p.Level)
	data := b.Bytes()

	doff := 0
	coff := 0
	mbit := bbit + dbit/10*10

	ndCur := nd
	for blocknum := 0; blocknum < p.Blocks; blocknum++ {
		if blocknum == p.Blocks-extra {
			ndCur = nd + 1
		} else if blocknum < p.Blocks-extra {
			ndCur = nd
		}

		bdata := data[doff/8 : doff/8+ndCur]
		cdata := data[p.DataBytes+coff/8 : p.DataBytes+coff/8+nc]
		bb := NewBitBlock(ndCur, nc, rs, bdata, cdata)

		// Determine editable bit range within this block.
		lo, hi := 0, ndCur*8
		if lo < bbit-doff {
			lo = bbit - doff
			if lo > hi {
				lo = hi
			}
		}
		if hi > mbit-doff {
			hi = mbit - doff
			if hi < lo {
				hi = lo
			}
		}

		// Preserve URL bits [0, lo) and padding bits [hi, ndCur*8).
		for i := 0; i < lo; i++ {
			if !bb.CanSet(uint(i), (bdata[i/8]>>uint(7-i&7))&1) {
				return errorResult("cannot preserve required bits")
			}
		}
		for i := hi; i < ndCur*8; i++ {
			if !bb.CanSet(uint(i), (bdata[i/8]>>uint(7-i&7))&1) {
				return errorResult("cannot preserve required bits")
			}
		}

		// Build pixel order for editable data + all check bits.
		order := make([]pixOrder, (hi-lo)+nc*8)
		for i := lo; i < hi; i++ {
			order[i-lo].Off = doff + i
		}
		for i := 0; i < nc*8; i++ {
			order[hi-lo+i].Off = p.DataBytes*8 + coff + i
		}
		for i := range order {
			po := &order[i]
			po.Priority = pixByOff[po.Off].Contrast << 8
		}
		sort.Sort(byPriority(order))

		// Try to set each pixel to its target value.
		for i := range order {
			po := &order[i]
			pinfo := &pixByOff[po.Off]
			bval := pinfo.Targ
			if bval < 128 {
				bval = 1 // want black → data bit 1
			} else {
				bval = 0 // want white → data bit 0
			}
			pix := pinfo.Pix
			if pix&coding.Invert != 0 {
				bval ^= 1
			}
			if pinfo.HardZero {
				bval = 0
			}

			var bi int
			if pix.Role() == coding.Data {
				bi = po.Off - doff
			} else {
				bi = po.Off - p.DataBytes*8 - coff + ndCur*8
			}
			if bb.CanSet(uint(bi), bval) {
				pinfo.Block = bb
				pinfo.Bit = uint(bi)
			}
		}
		bb.CopyOut()

		// Update expect grid.
		for i := 0; i < ndCur*8; i++ {
			pinfo := &pixByOff[doff+i]
			pix := p.Pixel[pinfo.Y][pinfo.X]
			if bb.B[i/8]&(1<<uint(7-i&7)) != 0 {
				pix ^= coding.Black
			}
			expect[pinfo.Y][pinfo.X] = pix&coding.Black != 0
		}
		for i := 0; i < nc*8; i++ {
			pinfo := &pixByOff[p.DataBytes*8+coff+i]
			pix := p.Pixel[pinfo.Y][pinfo.X]
			if bb.B[ndCur+i/8]&(1<<uint(7-i&7)) != 0 {
				pix ^= coding.Black
			}
			expect[pinfo.Y][pinfo.X] = pix&coding.Black != 0
		}

		doff += ndCur * 8
		coff += nc * 8
	}

	// Validate numeric digits: each 10-bit group must be < 1000.
	needRetry := false
	for i := 0; i < dbit/10; i++ {
		v := 0
		for j := 0; j < 10; j++ {
			bi := uint(bbit + 10*i + j)
			v <<= 1
			v |= int((data[bi/8] >> (7 - bi&7)) & 1)
		}
		if v >= 1000 {
			pinfo := &pixByOff[bbit+10*i+3]
			pinfo.Contrast = 1<<24 | pinfo.Contrast
			pinfo.HardZero = true
			needRetry = true
		}
		num[i*3+0] = byte(v/100 + '0')
		num[i*3+1] = byte(v/10%10 + '0')
		num[i*3+2] = byte(v%10 + '0')
	}
	if needRetry {
		return nil // signal retry
	}

	// Verify byte-level match.
	var b1 coding.Bits
	coding.String(url).Encode(&b1, p.Version)
	coding.Num(num).Encode(&b1, p.Version)
	b1.AddCheckBytes(p.Version, p.Level)
	if !bytes.Equal(b.Bytes(), b1.Bytes()) {
		return errorResult("internal error: byte mismatch after encoding")
	}

	// Produce final code.
	cc, err := p.Encode(coding.String(url), coding.Num(num))
	if err != nil {
		return errorResult(fmt.Sprintf("final encode: %v", err))
	}

	// Compute control stats and controlled grid.
	controlled := make([][]bool, cc.Size)
	for i := range controlled {
		controlled[i] = make([]bool, cc.Size)
	}
	stats := ControlStats{}
	for y, row := range p.Pixel {
		for x, pix := range row {
			r := pix.Role()
			if r != coding.Data && r != coding.Check {
				continue
			}
			stats.TotalDataCheckModules++
			pinfo := &pixByOff[pix.Offset()]
			if pinfo.Block != nil {
				controlled[y][x] = true
				isBlack := cc.Black(x, y)
				wantBlack := pinfo.Targ < 128
				if isBlack == wantBlack {
					stats.Matched++
				} else {
					stats.Unmatched++
				}
			} else {
				stats.Unmatched++
			}
		}
	}
	if stats.TotalDataCheckModules > 0 {
		stats.MatchRate = float64(stats.Matched) / float64(stats.TotalDataCheckModules)
	}

	border := 4
	return &EncodeResult{
		QR:         RenderQR(cc, border),
		ControlMap: RenderControlMap(cc, controlled, border),
		Stats:      stats,
	}
}

// rotatePlan permutes the Plan's Pixel grid.
func rotatePlan(p *coding.Plan, rot int) {
	rot = ((rot % 4) + 4) % 4
	if rot == 0 {
		return
	}

	N := len(p.Pixel)
	pix := make([][]coding.Pixel, N)
	apix := make([]coding.Pixel, N*N)
	for i := range pix {
		pix[i], apix = apix[:N], apix[N:]
	}

	switch rot {
	case 1:
		for y := 0; y < N; y++ {
			for x := 0; x < N; x++ {
				pix[y][x] = p.Pixel[x][N-1-y]
			}
		}
	case 2:
		for y := 0; y < N; y++ {
			for x := 0; x < N; x++ {
				pix[y][x] = p.Pixel[N-1-y][N-1-x]
			}
		}
	case 3:
		for y := 0; y < N; y++ {
			for x := 0; x < N; x++ {
				pix[y][x] = p.Pixel[N-1-x][y]
			}
		}
	}

	p.Pixel = pix
}
