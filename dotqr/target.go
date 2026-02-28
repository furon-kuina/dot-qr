package dotqr

// Target holds a binary pixel matrix and its size.
type Target struct {
	Matrix [][]int
	Size   int
}

// ParseMatrix normalizes raw matrix values (non-zero→255) and
// center-pads or center-crops to qrSize x qrSize.
func ParseMatrix(raw [][]int, qrSize int) *Target {
	if len(raw) == 0 {
		m := makeGrid(qrSize)
		return &Target{Matrix: m, Size: qrSize}
	}

	// Normalize: non-zero → 255
	rows := len(raw)
	maxCols := 0
	for _, row := range raw {
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}

	norm := make([][]int, rows)
	for y, row := range raw {
		norm[y] = make([]int, maxCols)
		for x, v := range row {
			if v != 0 {
				norm[y][x] = 255
			}
		}
	}

	if rows == qrSize && maxCols == qrSize {
		return &Target{Matrix: norm, Size: qrSize}
	}

	out := makeGrid(qrSize)

	if rows <= qrSize && maxCols <= qrSize {
		// Center-pad
		dy := (qrSize - rows) / 2
		dx := (qrSize - maxCols) / 2
		for y := 0; y < rows; y++ {
			for x := 0; x < maxCols; x++ {
				out[dy+y][dx+x] = norm[y][x]
			}
		}
	} else {
		// Center-crop
		dy := (rows - qrSize) / 2
		dx := (maxCols - qrSize) / 2
		for y := 0; y < qrSize; y++ {
			sy := dy + y
			if sy < 0 || sy >= rows {
				continue
			}
			for x := 0; x < qrSize; x++ {
				sx := dx + x
				if sx < 0 || sx >= maxCols {
					continue
				}
				out[y][x] = norm[sy][sx]
			}
		}
	}

	return &Target{Matrix: out, Size: qrSize}
}

// Lookup returns the target value and binary edge contrast for pixel (x, y).
func (t *Target) Lookup(x, y int) (targ byte, contrast int) {
	if y < 0 || y >= len(t.Matrix) || x < 0 || x >= len(t.Matrix[y]) {
		return 255, -1
	}
	v := t.Matrix[y][x]
	targ = byte(v)
	contrast = binaryContrast(t.Matrix, x, y)
	return
}

// binaryContrast counts how many of the pixel's neighbors (5x5 window)
// differ from it, scaled to 0-256.
func binaryContrast(matrix [][]int, x, y int) int {
	v := matrix[y][x]
	diff := 0
	total := 0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			ny, nx := y+dy, x+dx
			if ny >= 0 && ny < len(matrix) && nx >= 0 && nx < len(matrix[ny]) {
				if matrix[ny][nx] != v {
					diff++
				}
				total++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return diff * 256 / total
}

// RotateMatrix rotates a matrix by rot*90 degrees clockwise.
func RotateMatrix(matrix [][]int, rot int) [][]int {
	rot = ((rot % 4) + 4) % 4
	if rot == 0 || len(matrix) == 0 {
		return matrix
	}

	rows := len(matrix)
	cols := len(matrix[0])

	switch rot {
	case 1: // 90° clockwise
		out := make([][]int, cols)
		for i := range out {
			out[i] = make([]int, rows)
		}
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				out[x][rows-1-y] = matrix[y][x]
			}
		}
		return out
	case 2: // 180°
		out := make([][]int, rows)
		for i := range out {
			out[i] = make([]int, cols)
		}
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				out[rows-1-y][cols-1-x] = matrix[y][x]
			}
		}
		return out
	case 3: // 270° clockwise
		out := make([][]int, cols)
		for i := range out {
			out[i] = make([]int, rows)
		}
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				out[cols-1-x][y] = matrix[y][x]
			}
		}
		return out
	}
	return matrix
}

func makeGrid(size int) [][]int {
	m := make([][]int, size)
	arr := make([]int, size*size)
	for i := range m {
		m[i], arr = arr[:size], arr[size:]
	}
	return m
}
