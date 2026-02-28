package dotqr

import (
	"fmt"
	"strings"

	"rsc.io/qr/coding"
)

const defaultBorder = 4

// RenderQR renders a coding.Code as an SVG string with a quiet zone border.
// Black modules are merged per row for smaller SVG output.
func RenderQR(code *coding.Code, border int) string {
	if border < 0 {
		border = defaultBorder
	}
	size := code.Size
	total := size + 2*border

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, total, total)
	b.WriteString(`<rect width="100%" height="100%" fill="white"/>`)

	for y := 0; y < size; y++ {
		x := 0
		for x < size {
			if !code.Black(x, y) {
				x++
				continue
			}
			// Find run of black pixels
			x0 := x
			for x < size && code.Black(x, y) {
				x++
			}
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="1" fill="black"/>`,
				border+x0, border+y, x-x0)
		}
	}

	b.WriteString(`</svg>`)
	return b.String()
}

// RenderControlMap renders an SVG showing which pixels were controlled.
// Colors: #000/#fff = controlled black/white, #3f3f3f/#bfbfbf = uncontrolled.
func RenderControlMap(code *coding.Code, controlled [][]bool, border int) string {
	if border < 0 {
		border = defaultBorder
	}
	size := code.Size
	total := size + 2*border

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">`, total, total)
	b.WriteString(`<rect width="100%" height="100%" fill="#bfbfbf"/>`)

	type run struct {
		x, w int
		color string
	}

	for y := 0; y < size; y++ {
		var runs []run
		x := 0
		for x < size {
			isBlack := code.Black(x, y)
			isCtrl := y < len(controlled) && x < len(controlled[y]) && controlled[y][x]
			var color string
			if isCtrl {
				if isBlack {
					color = "#000"
				} else {
					color = "#fff"
				}
			} else {
				if isBlack {
					color = "#3f3f3f"
				} else {
					color = "#bfbfbf"
				}
			}

			x0 := x
			x++
			// Merge adjacent same-color pixels
			for x < size {
				nextBlack := code.Black(x, y)
				nextCtrl := y < len(controlled) && x < len(controlled[y]) && controlled[y][x]
				var nextColor string
				if nextCtrl {
					if nextBlack {
						nextColor = "#000"
					} else {
						nextColor = "#fff"
					}
				} else {
					if nextBlack {
						nextColor = "#3f3f3f"
					} else {
						nextColor = "#bfbfbf"
					}
				}
				if nextColor != color {
					break
				}
				x++
			}

			// Skip background-color runs (bfbfbf is the background)
			if color != "#bfbfbf" {
				runs = append(runs, run{x0, x - x0, color})
			}
		}
		for _, r := range runs {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="1" fill="%s"/>`,
				border+r.x, border+y, r.w, r.color)
		}
	}

	b.WriteString(`</svg>`)
	return b.String()
}
