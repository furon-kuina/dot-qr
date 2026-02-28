package dotqr

import (
	"bytes"
	"fmt"

	"rsc.io/qr/gf256"
)

// BitBlock represents a Reed-Solomon block with Gaussian elimination
// for controlling individual bits. Ported from rsc/qr/qart.
type BitBlock struct {
	DataBytes  int
	CheckBytes int
	B          []byte   // current data+check bytes
	M          [][]byte // elimination matrix rows
	Tmp        []byte   // temp buffer for ECC check
	RS         *gf256.RSEncoder
	bdata      []byte // pointer into original data slice
	cdata      []byte // pointer into original check slice
}

// NewBitBlock creates a BitBlock for nd data bytes and nc check bytes.
// dat and cdata are slices into the encoded byte stream that this block
// will write back to via CopyOut.
func NewBitBlock(nd, nc int, rs *gf256.RSEncoder, dat, cdata []byte) *BitBlock {
	b := &BitBlock{
		DataBytes:  nd,
		CheckBytes: nc,
		B:          make([]byte, nd+nc),
		Tmp:        make([]byte, nc),
		RS:         rs,
		bdata:      dat,
		cdata:      cdata,
	}
	copy(b.B, dat)
	rs.ECC(b.B[:nd], b.B[nd:])
	b.check()
	if !bytes.Equal(b.Tmp, cdata) {
		panic("cdata mismatch in NewBitBlock")
	}

	// Build elimination matrix: row i = effect of flipping data bit i.
	b.M = make([][]byte, nd*8)
	for i := range b.M {
		row := make([]byte, nd+nc)
		b.M[i] = row
		row[i/8] = 1 << (7 - uint(i%8))
		rs.ECC(row[:nd], row[nd:])
	}
	return b
}

// CanSet performs row reduction to check if bit bi can be forced to bval.
// If successful, the bit is locked and removed from the elimination matrix.
func (b *BitBlock) CanSet(bi uint, bval byte) bool {
	found := false
	m := b.M
	for j, row := range m {
		if row[bi/8]&(1<<(7-bi&7)) == 0 {
			continue
		}
		if !found {
			found = true
			if j != 0 {
				m[0], m[j] = m[j], m[0]
			}
			continue
		}
		for k := range row {
			row[k] ^= m[0][k]
		}
	}
	if !found {
		return false
	}

	targ := m[0]

	// Subtract from saved-away (already-set) rows too.
	for _, row := range m[len(m):cap(m)] {
		if row[bi/8]&(1<<(7-bi&7)) == 0 {
			continue
		}
		for k := range row {
			row[k] ^= targ[k]
		}
	}

	// Apply to data if needed.
	if (b.B[bi/8]>>(7-bi&7))&1 != bval {
		for j, v := range targ {
			b.B[j] ^= v
		}
	}
	b.check()

	// Remove row from active matrix.
	n := len(m) - 1
	m[0], m[n] = m[n], m[0]
	b.M = m[:n]

	return true
}

// CopyOut writes the modified B back to the original data/check slices.
func (b *BitBlock) CopyOut() {
	b.check()
	copy(b.bdata, b.B[:b.DataBytes])
	copy(b.cdata, b.B[b.DataBytes:])
}

// check verifies the ECC invariant.
func (b *BitBlock) check() {
	b.RS.ECC(b.B[:b.DataBytes], b.Tmp)
	if !bytes.Equal(b.B[b.DataBytes:], b.Tmp) {
		panic(fmt.Sprintf("ecc mismatch\n%x\n%x", b.B[b.DataBytes:], b.Tmp))
	}
}
