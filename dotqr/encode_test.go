package dotqr

import (
	"strings"
	"testing"
)

func TestParseMatrixPad(t *testing.T) {
	raw := [][]int{{1, 0}, {0, 1}}
	targ := ParseMatrix(raw, 5)
	if targ.Size != 5 {
		t.Fatalf("size = %d, want 5", targ.Size)
	}
	if len(targ.Matrix) != 5 {
		t.Fatalf("rows = %d, want 5", len(targ.Matrix))
	}
	// Center of 5x5 with 2x2 input: offset (1,1)
	if targ.Matrix[1][1] != 255 {
		t.Errorf("Matrix[1][1] = %d, want 255", targ.Matrix[1][1])
	}
	if targ.Matrix[1][2] != 0 {
		t.Errorf("Matrix[1][2] = %d, want 0", targ.Matrix[1][2])
	}
}

func TestParseMatrixCrop(t *testing.T) {
	raw := make([][]int, 10)
	for i := range raw {
		raw[i] = make([]int, 10)
	}
	raw[5][5] = 1
	targ := ParseMatrix(raw, 5)
	if targ.Size != 5 {
		t.Fatalf("size = %d, want 5", targ.Size)
	}
}

func TestRotateMatrix(t *testing.T) {
	m := [][]int{
		{1, 0, 0},
		{0, 0, 0},
		{0, 0, 0},
	}
	r := RotateMatrix(m, 1)
	// 90° CW: top-left goes to top-right
	if r[0][2] != 1 {
		t.Errorf("after 90° rotation, [0][2] = %d, want 1", r[0][2])
	}
}

func TestBinaryContrast(t *testing.T) {
	m := [][]int{
		{0, 0, 0, 0, 0},
		{0, 0, 255, 0, 0},
		{0, 255, 255, 255, 0},
		{0, 0, 255, 0, 0},
		{0, 0, 0, 0, 0},
	}
	// Center pixel (2,2) is 255, surrounded by mix → should have some contrast
	c := binaryContrast(m, 2, 2)
	if c == 0 {
		t.Error("expected non-zero contrast for edge pixel")
	}
	// Corner pixel (0,0) is 0, neighbors mostly 0 → lower contrast
	c0 := binaryContrast(m, 0, 0)
	if c0 > c {
		t.Errorf("corner contrast %d should be <= center contrast %d", c0, c)
	}
}

func TestEncodeBasic(t *testing.T) {
	req := &EncodeRequest{
		URL:     "https://example.com",
		Version: 3,
		Mask:    0,
	}
	result := Encode(req)
	if result.Error != "" {
		t.Fatalf("Encode failed: %s", result.Error)
	}
	if !strings.Contains(result.QR, "<svg") {
		t.Error("QR output does not contain SVG")
	}
	if !strings.Contains(result.ControlMap, "<svg") {
		t.Error("ControlMap output does not contain SVG")
	}
	if result.Stats.TotalDataCheckModules == 0 {
		t.Error("expected non-zero TotalDataCheckModules")
	}
}

func TestEncodeWithTarget(t *testing.T) {
	// 29x29 grid for version 3
	size := 29
	target := make([][]int, size)
	for y := range target {
		target[y] = make([]int, size)
		for x := range target[y] {
			// Checkerboard
			if (x+y)%2 == 0 {
				target[y][x] = 1
			}
		}
	}
	req := &EncodeRequest{
		URL:     "https://example.com",
		Target:  target,
		Version: 3,
		Mask:    0,
	}
	result := Encode(req)
	if result.Error != "" {
		t.Fatalf("Encode with target failed: %s", result.Error)
	}
	if result.Stats.Matched == 0 {
		t.Error("expected some matched pixels with checkerboard target")
	}
}

func TestEncodeAutoMask(t *testing.T) {
	req := &EncodeRequest{
		URL:     "https://example.com",
		Version: 2,
		Mask:    -1,
	}
	result := Encode(req)
	if result.Error != "" {
		t.Fatalf("Encode auto-mask failed: %s", result.Error)
	}
	if !strings.Contains(result.QR, "<svg") {
		t.Error("QR output does not contain SVG")
	}
}

func TestEncodeValidation(t *testing.T) {
	tests := []struct {
		name string
		req  EncodeRequest
	}{
		{"empty URL", EncodeRequest{URL: "", Version: 1, Mask: 0}},
		{"version 0", EncodeRequest{URL: "https://x.com", Version: 0, Mask: 0}},
		{"version 9", EncodeRequest{URL: "https://x.com", Version: 9, Mask: 0}},
		{"mask 8", EncodeRequest{URL: "https://x.com", Version: 1, Mask: 8}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Encode(&tt.req)
			if result.Error == "" {
				t.Error("expected error")
			}
		})
	}
}
