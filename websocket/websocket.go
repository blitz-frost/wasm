//go:build wasm && js

// Package websocket wraps the Javascript Websocket API.
package websocket

import (
	"syscall/js"
	"time"

	"github.com/blitz-frost/wasm"
)

const (
	CodeNormal          Code = 1000
	CodeGoingAway       Code = 1001
	CodeProtocolError   Code = 1002
	CodeUnsupported     Code = 1003
	CodeReserved        Code = 1004
	CodeNoStatus        Code = 1005
	CodeAbnormal        Code = 1006
	CodeInvalidFrame    Code = 1007
	CodePolicyViolation Code = 1008
	CodeTooBig          Code = 1009
	CodeMandatory       Code = 1010
	CodeInternalError   Code = 1011
	CodeRestart         Code = 1012
	CodeTryAgain        Code = 1013
	CodeBadGateway      Code = 1014
	CodeTLS             Code = 1015
)

type Code int

type Conn struct {
	V wasm.Object // JS websocket object

	_close         func(Code)
	_messageBinary func(wasm.Bytes)
	_messageText   func(string)

	_closeFn   wasm.DynamicFunction
	_messageFn wasm.DynamicFunction
	_openFn    wasm.DynamicFunction
}

func ConnMake(url string) (*Conn, error) {
	class := wasm.ClassGet("WebSocket")
	ws, err := class.New(url)
	if err != nil {
		return nil, err
	}

	ws.Set("binaryType", "arraybuffer") // requires ones less async function call to read

	x := &Conn{
		V:              ws,
		_messageBinary: func(wasm.Bytes) {},
		_messageText:   func(string) {},
	}

	fn := func(this wasm.Value, args []wasm.Value) (wasm.Any, error) {
		if x._close != nil {
			code := args[0].Get("code")
			x._close(Code(code.Int()))
		}

		x._wipe()

		return nil, nil
	}
	x._closeFn.Remake(fn)
	x.V.Set("onclose", x._closeFn.Value())

	fn = func(this wasm.Value, args []wasm.Value) (wasm.Any, error) {
		data := args[0].Get("data")
		if data.Type() == js.TypeString {
			x._messageText(data.String())
			return nil, nil
		}

		x._messageBinary(wasm.Buffer(data).View())
		return nil, nil
	}
	x._messageFn.Remake(fn)
	x.V.Set("onmessage", x._messageFn.Value())

	// the error event is useless as it provides no information, and is always followed by close
	// so we don't bother using it

	return x, nil
}

func (x *Conn) Close() {
	// this is the only code that makes sense, since the JS API only accepts it or a custom 3000-4999 value
	x.V.CallRaw("close", 1000) // supposedly doesn't throw
}

func (x *Conn) CloseHandle(fn func(Code)) {
	x._close = fn
}

func (x *Conn) InputChainBinary(dst func(wasm.Bytes)) {
	x._messageBinary = dst
}

func (x *Conn) InputChainText(dst func(string)) {
	x._messageText = dst
}

func (x *Conn) OpenHandle(fn func()) {
	exec := func(this wasm.Value, args []wasm.Value) (wasm.Any, error) {
		fn()
		return nil, nil
	}
	x._openFn.Remake(exec)
	x.V.Set("onopen", x._openFn.Value())
}

// Wait blocks until the currently buffered data is written out, or the websocket closes.
// Since the JS API doesn't have an event for this, the current buffer amount is checked every d time.
//
// Must not be called from the event loop.
func (x *Conn) Wait(d time.Duration) {
	for {
		if x.V.Get("readyState").Int() == 3 {
			return
		}

		if x.V.Get("bufferedAmount").Int() == 0 {
			return
		}

		time.Sleep(d)
	}
}

func (x *Conn) WriteBinary(b wasm.Bytes) error {
	_, err := x.V.Call("send", b.Value())
	return err
}

func (x *Conn) WriteText(s string) error {
	_, err := x.V.Call("send", s)
	return err
}

func (x *Conn) _wipe() {
	x._closeFn.Wipe()
	x._messageFn.Wipe()
	x._openFn.Wipe()
}
