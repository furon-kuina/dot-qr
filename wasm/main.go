//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/furon-kuina/dot-qr/dotqr"
)

func main() {
	js.Global().Set("dotqr_encode", js.FuncOf(encode))
	select {}
}

func encode(this js.Value, args []js.Value) interface{} {
	if len(args) < 1 {
		return jsonErrorResult("missing argument")
	}
	input := args[0].String()

	var req dotqr.EncodeRequest
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		return jsonErrorResult("invalid JSON: " + err.Error())
	}

	result := dotqr.Encode(&req)

	out, err := json.Marshal(result)
	if err != nil {
		return jsonErrorResult("marshal error: " + err.Error())
	}
	return string(out)
}

func jsonErrorResult(msg string) string {
	r := dotqr.EncodeResult{Error: msg}
	out, _ := json.Marshal(r)
	return string(out)
}
