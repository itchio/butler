package butlerd

import (
	"context"
	"errors"
	"fmt"

	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/savior"
	"github.com/itchio/wharf/pwr/patcher"
)

type Error interface {
	error
	RpcErrorCode() int64
	RpcErrorMessage() string
	RpcErrorData() map[string]interface{}
}

type RpcError struct {
	Code    int64
	Message string
}

var _ Error = (*RpcError)(nil)

func StandardRpcError(Code int64) Error {
	var message string = "Unknown error"
	switch Code {
	case jsonrpc2.CodeParseError:
		message = "Parse error"
	case jsonrpc2.CodeInvalidRequest:
		message = "Invalid request"
	case jsonrpc2.CodeMethodNotFound:
		message = "Method not found"
	case jsonrpc2.CodeInvalidParams:
		message = "Invalid params"
	case jsonrpc2.CodeInternalError:
		message = "Internal error"
	}
	return &RpcError{Code: Code, Message: message}
}

func (re *RpcError) RpcErrorCode() int64 {
	return re.Code
}

func (re *RpcError) RpcErrorMessage() string {
	return re.Message
}

func (re *RpcError) RpcErrorData() map[string]interface{} {
	return nil
}

func (re *RpcError) Error() string {
	return fmt.Sprintf("RPC error %d: %s", re.Code, re.Message)
}

// CodedError gives an error a code and a message for the client. Error()
// keeps the original text for the log. Message defaults to the code's own
type CodedError struct {
	Code    Code
	Message string
	Data    map[string]interface{}
	Err     error
}

var _ Error = (*CodedError)(nil)

func (ce *CodedError) Error() string {
	if ce.Err == nil {
		return ce.RpcErrorMessage()
	}
	return ce.Err.Error()
}

// Format lets %+v print the stack trace Err carries
func (ce *CodedError) Format(s fmt.State, verb rune) {
	if f, ok := ce.Err.(fmt.Formatter); ok {
		f.Format(s, verb)
		return
	}
	fmt.Fprintf(s, fmt.FormatString(s, verb), ce.Error())
}

func (ce *CodedError) Unwrap() error {
	return ce.Err
}

func (ce *CodedError) RpcErrorCode() int64 {
	return int64(ce.Code)
}

func (ce *CodedError) RpcErrorMessage() string {
	if ce.Message == "" {
		return ce.Code.RpcErrorMessage()
	}
	return ce.Message
}

func (ce *CodedError) RpcErrorData() map[string]interface{} {
	return ce.Data
}

//

type causer interface {
	Cause() error
}

func AsButlerdError(err error) (Error, bool) {
	if ee, ok := asButlerdError(err); ok {
		return ee, true
	}
	// Only when nothing more specific was found: a cancelled context can
	// surface from any read, under any wrapping.
	if errors.Is(err, context.Canceled) {
		return CodeOperationCancelled, true
	}
	return nil, false
}

func asButlerdError(err error) (Error, bool) {
	if err == nil {
		return nil, false
	}

	if err == savior.ErrStop || err == patcher.ErrStop {
		return CodeOperationCancelled, true
	}

	if se, ok := err.(causer); ok {
		return asButlerdError(se.Cause())
	}

	if ee, ok := err.(Error); ok {
		return ee, true
	}

	return nil, false
}
