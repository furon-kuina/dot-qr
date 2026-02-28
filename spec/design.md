# dot-qr: Pixel-Perfect QR Art Generator

## Overview

dot-qr is a client-side web application that generates QR codes with embedded binary pixel art. The user provides a target bitmap (as a text/JSON 2D binary matrix) and a URL, and the tool manipulates QR code data/check bits so that the rendered modules match the target pattern as closely as possible — while keeping the QR code fully scannable.

This is based on the technique from [rsc.io/qr/qart](https://github.com/rsc/qr/blob/master/qart/qr.go), but **skips the image-decode step** entirely, accepting a raw binary pixel matrix instead of a photograph. This gives users perfect control over every target pixel.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Browser (Client)                      │
│                                                          │
│  ┌──────────────┐     ┌──────────────────────────────┐  │
│  │  HTML/CSS/JS  │────▶│   Go WASM Module              │  │
│  │  Frontend     │◀────│                                │  │
│  │               │     │  - Parse binary matrix input   │  │
│  │  - Textarea   │     │  - QR planning (version/mask)  │  │
│  │    for matrix │     │  - Bit manipulation (GF(256))  │  │
│  │  - URL input  │     │  - Reed-Solomon ECC            │  │
│  │  - Version/   │     │  - SVG generation              │  │
│  │    mask knobs │     │  - Control map generation      │  │
│  │  - SVG render │     │                                │  │
│  │  - Control    │     └──────────────────────────────┘  │
│  │    map view   │                                       │
│  └──────────────┘                                        │
└─────────────────────────────────────────────────────────┘
```

- **Go WASM module**: Core QR generation logic compiled to WebAssembly. Handles all encoding, bit manipulation, and SVG output.
- **HTML/CSS/JS frontend**: Minimal UI with a textarea for the binary matrix, URL input, parameter controls, and SVG display area.

## Core Algorithm

The algorithm is adapted from `rsc/qr/qart` with the image pipeline removed:

### 1. Input: Binary Target Matrix

Instead of decoding an image and computing grayscale brightness, the user directly provides a 2D binary matrix (`[][]int` where values are `0` (white) or `255` (black)).

The matrix dimensions must match the QR code module grid size: `17 + 4*version` modules on each side. If the user's matrix is smaller, it is centered with white padding. If larger, it is cropped to fit.

### 2. QR Code Planning

Using the `coding.NewPlan()` function (from `rsc.io/qr/coding`):
- Create a plan for the specified QR version (1-8), error correction level L, and mask pattern (0-7).
- The plan maps every (x, y) module to a role: Data, Check, Format, Version, Finder, Timing, Alignment, or unused.
- Each Data/Check module has an **offset** into the encoded byte stream.

### 3. URL Encoding with Numeric Padding

The payload is structured as: `<user-url>#<numeric-padding>`

- The URL is encoded in byte mode.
- The remaining data capacity is filled with numeric-mode digits (0-9), which encode 10 bits per 3 digits.
- These numeric digits are the **free bits** that can be manipulated to match the target.

### 4. Bit Block Construction and Gaussian Elimination

For each Reed-Solomon block:
- Build a **matrix M** where row `i` represents the effect of flipping data bit `i` on all data + check bytes (via Reed-Solomon).
- Use Gaussian elimination to determine which bits can be independently set without breaking ECC.
- The `canSet(bi, bval)` function performs row reduction to check if bit `bi` can be forced to value `bval`.

### 5. Pixel Priority and Assignment

For each editable pixel (data or check module):
- Look up the target value from the binary matrix: `0` (white) or `255` (black).
- Compute a **priority** based on local contrast (how different is this pixel from its neighbors). High-contrast pixels are set first since they contribute most to visual clarity.
- Sort pixels by priority (descending).
- For each pixel in priority order, attempt `canSet()`. If successful, the bit is locked in.

### 6. Validation

After all bits are assigned:
- Verify the encoded data decodes back to valid numeric digits (each 10-bit group < 1000).
- If any group overflows, mark a bit as `HardZero` and retry the entire encoding loop.
- Confirm the final byte stream matches `String(url) + Num(digits)`.

### 7. SVG Output

Render the final QR code as an SVG:
- Each module is a `<rect>` element (black or white).
- Uniform black/white styling — no visual distinction between art region and structural elements.
- The SVG includes a quiet zone border (4 modules).

### 8. Control Map Output

A separate SVG showing which pixels were successfully controlled:
- **Black**: Controlled pixel, set to black as requested.
- **White**: Controlled pixel, set to white as requested.
- **Dark gray** (`#3f3f3f`): Uncontrolled pixel that happens to be black.
- **Light gray** (`#bfbfbf`): Uncontrolled pixel that happens to be white.

## Go Packages

### `qr/` — Forked QR Core

Forked/adapted from `rsc.io/qr/coding` and `rsc.io/qr/gf256`. Contains:

| File | Responsibility |
|------|---------------|
| `qr/coding/plan.go` | `NewPlan()`, pixel role assignment, mask application |
| `qr/coding/encode.go` | `Bits`, `String`, `Num` encoding, `AddCheckBytes` |
| `qr/coding/pixel.go` | `Pixel` type, roles (Data, Check, Format, etc.) |
| `qr/gf256/gf256.go` | GF(256) field arithmetic, `RSEncoder` |

These are vendored/forked to ensure WASM compatibility (remove any OS-dependent code).

### `dotqr/` — Pixel Art QR Engine

The main engine that replaces `qart/qr.go`:

| File | Responsibility |
|------|---------------|
| `dotqr/encode.go` | `Encode()` — main orchestration function |
| `dotqr/bitblock.go` | `BitBlock`, `canSet()`, Gaussian elimination |
| `dotqr/target.go` | Binary matrix parsing and validation |
| `dotqr/svg.go` | SVG rendering for QR code and control map |

### `wasm/` — WASM Entry Point

| File | Responsibility |
|------|---------------|
| `wasm/main.go` | `main()`, JS interop via `syscall/js` |

### `web/` — Frontend

| File | Responsibility |
|------|---------------|
| `web/index.html` | Single-page app shell |
| `web/app.js` | UI logic, WASM loading, textarea handling |
| `web/style.css` | Minimal styling |

## Data Structures

### Input: `EncodeRequest`

```go
type EncodeRequest struct {
    // URL to encode in the QR code.
    URL string

    // Target is the binary pixel matrix.
    // Values: 0 = want white module, 1 = want black module.
    // Dimensions should be (17 + 4*Version) x (17 + 4*Version).
    // If smaller, centered with white padding.
    // If larger, cropped from center.
    Target [][]int

    // Version is the QR version (1-8). Higher = more modules.
    Version int

    // Mask is the QR mask pattern (0-7).
    // The tool can auto-select the best mask if set to -1.
    Mask int

    // Rotation rotates the target matrix (0, 1, 2, 3 = 0, 90, 180, 270 degrees).
    Rotation int
}
```

### Output: `EncodeResult`

```go
type EncodeResult struct {
    // QR is the SVG string of the final QR code.
    QR string

    // ControlMap is the SVG string showing controlled vs uncontrolled pixels.
    ControlMap string

    // Stats reports how many pixels were successfully controlled.
    Stats ControlStats

    // Error is non-empty if encoding failed.
    Error string
}

type ControlStats struct {
    // Total number of data+check modules in the QR code.
    TotalDataCheckModules int

    // Number of modules that matched the target.
    Matched int

    // Number of modules that could not be set to match.
    Unmatched int

    // Match percentage.
    MatchRate float64
}
```

## JS ↔ WASM Interface

The Go WASM module exposes a single function to JavaScript:

```go
// Registered via js.Global().Set("dotqr_encode", ...)
func encode(this js.Value, args []js.Value) interface{} {
    // args[0]: JSON string of EncodeRequest
    // Returns: JSON string of EncodeResult
}
```

JavaScript calls it as:

```js
const result = JSON.parse(dotqr_encode(JSON.stringify(request)));
```

## Frontend UI

### Layout

```
┌───────────────────────────────────────────────────┐
│  dot-qr — Pixel-Perfect QR Art                    │
├───────────────────────────────────────────────────┤
│                                                    │
│  URL: [________________________]                   │
│                                                    │
│  Version: [3 ▼]   Mask: [Auto ▼]   Rotation: [0▼]│
│                                                    │
│  Target Matrix (text):                             │
│  ┌─────────────────────────────────┐               │
│  │ 0 0 0 0 0 0 0 0 0 0 0 0 0 ...  │               │
│  │ 0 0 1 1 1 0 0 1 1 0 0 0 0 ...  │               │
│  │ 0 1 0 0 0 1 0 0 1 0 0 0 0 ...  │               │
│  │ ...                             │               │
│  └─────────────────────────────────┘               │
│                                                    │
│  [Generate]                                        │
│                                                    │
│  ┌──────────────┐  ┌──────────────┐               │
│  │              │  │              │               │
│  │   QR Code    │  │ Control Map  │               │
│  │   (SVG)      │  │   (SVG)      │               │
│  │              │  │              │               │
│  └──────────────┘  └──────────────┘               │
│                                                    │
│  Stats: 412/580 pixels matched (71.0%)             │
│                                                    │
│  [Download SVG]                                    │
│                                                    │
└───────────────────────────────────────────────────┘
```

### Matrix Input Format

The textarea accepts a space-or-newline-separated grid of `0` and `1` values:

```
0 0 0 0 0 0 0
0 0 1 1 1 0 0
0 1 0 0 0 1 0
0 1 0 0 0 1 0
0 1 0 0 0 1 0
0 0 1 1 1 0 0
0 0 0 0 0 0 0
```

Alternatively, a compact format without spaces:

```
0000000
0011100
0100010
0100010
0100010
0011100
0000000
```

Or JSON:

```json
[[0,0,0,0,0,0,0],[0,0,1,1,1,0,0],[0,1,0,0,0,1,0],...]
```

The parser auto-detects the format.

## Key Differences from Original `qart`

| Aspect | Original `qart` | `dot-qr` |
|--------|-----------------|-----------|
| Input | PNG/JPEG image file | Binary pixel matrix (text/JSON) |
| Target values | Grayscale 0-255 (from image luminance) | Binary 0 or 255 only |
| Dithering | Optional Floyd-Steinberg error diffusion | Not needed (binary input has no quantization error) |
| Contrast calc | Local variance of grayscale neighborhood | Local XOR density of binary neighborhood |
| Output | PNG raster image | SVG vector |
| `makeTarg()` | Decodes image, resizes, computes luminance | Replaced by direct matrix parsing |
| `decode()` | Image decode + resize | Removed entirely |
| Platform | Web (WASM) or server | Web (WASM) only |
| Randomization | Optional random priority perturbation | Deterministic by default, optional randomization |

## Contrast Calculation for Binary Input

The original qart computes contrast as local variance of grayscale values. For binary input, we adapt this to **local binary edge density**:

```go
func binaryContrast(target [][]int, x, y int) int {
    // Count how many of the pixel's neighbors differ from it.
    // Higher count = more visually important edge pixel = higher priority.
    v := target[y][x]
    diff := 0
    total := 0
    for dy := -2; dy <= 2; dy++ {
        for dx := -2; dx <= 2; dx++ {
            ny, nx := y+dy, x+dx
            if ny >= 0 && ny < len(target) && nx >= 0 && nx < len(target[ny]) {
                if target[ny][nx] != v {
                    diff++
                }
                total++
            }
        }
    }
    // Scale to match original contrast range expectations.
    return diff * 256 / total
}
```

This ensures edge pixels (which define the shape of the artwork) get highest priority during bit assignment.

## SVG Generation

### QR Code SVG

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {size+8} {size+8}">
  <rect width="100%" height="100%" fill="white"/>
  <!-- One rect per black module -->
  <rect x="{4+x}" y="{4+y}" width="1" height="1" fill="black"/>
  ...
</svg>
```

- Quiet zone: 4 modules on each side.
- Each module is 1 SVG unit. The `viewBox` makes it resolution-independent.
- Adjacent black modules on the same row are merged into wider rects for smaller SVG file size.

### Control Map SVG

Same structure but with four colors:
- `#000000` — Controlled, set to black
- `#ffffff` — Controlled, set to white
- `#3f3f3f` — Uncontrolled, black
- `#bfbfbf` — Uncontrolled, white

## Build & Development

### Prerequisites

- Go 1.22+
- A static file server (or `python -m http.server`) for local development

### Build WASM

```bash
GOOS=js GOARCH=wasm go build -o web/main.wasm ./wasm/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
```

### Local Development

```bash
cd web && python3 -m http.server 8080
# Open http://localhost:8080
```

### Project Structure

```
dot-qr/
├── spec/
│   └── design.md           # This document
├── dotqr/
│   ├── encode.go            # Main Encode() function
│   ├── bitblock.go          # BitBlock, canSet(), Gaussian elimination
│   ├── target.go            # Binary matrix parsing, contrast calculation
│   └── svg.go               # SVG rendering (QR + control map)
├── qr/
│   ├── coding/
│   │   ├── plan.go          # QR plan generation
│   │   ├── encode.go        # Bit encoding (String, Num)
│   │   └── pixel.go         # Pixel type and roles
│   └── gf256/
│       └── gf256.go         # GF(256) arithmetic, RS encoder
├── wasm/
│   └── main.go              # WASM entry point, JS bridge
├── web/
│   ├── index.html           # Single-page app
│   ├── app.js               # UI logic
│   ├── style.css            # Styles
│   ├── main.wasm            # Compiled WASM (gitignored)
│   └── wasm_exec.js         # Go WASM support (gitignored)
├── go.mod
├── go.sum
└── Makefile                 # Build commands
```

## Error Handling

| Error Condition | Handling |
|----------------|----------|
| URL too long for QR version | Return error suggesting higher version |
| Matrix dimensions mismatch | Auto-pad/crop with warning in stats |
| No valid mask produces scannable result | Try all 8 masks, pick best match rate |
| Numeric overflow (10-bit group >= 1000) | Retry loop with `HardZero` constraint (same as original) |
| WASM load failure | Show error banner with browser compatibility note |

## Auto-Mask Selection

When `Mask` is set to `-1`, the tool tries all 8 mask patterns and selects the one with the highest `MatchRate`. This is different from standard QR mask selection (which minimizes a penalty score) — here we optimize for pixel art fidelity.

```go
func encodeBestMask(req *EncodeRequest) *EncodeResult {
    var best *EncodeResult
    for mask := 0; mask < 8; mask++ {
        req.Mask = mask
        result := encode(req)
        if result.Error != "" {
            continue
        }
        if best == nil || result.Stats.MatchRate > best.Stats.MatchRate {
            best = result
        }
    }
    return best
}
```

## Future Extensions (Out of Scope)

These are explicitly **not** in the initial implementation but noted for future consideration:

- Grid canvas pixel editor (click-to-toggle UI)
- PNG/raster output format
- Color QR codes (colored modules)
- Custom module shapes (rounded, dots)
- Importing images to auto-convert to binary matrices
- Multi-URL batch generation
- QR version auto-selection based on URL length
