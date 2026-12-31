package mtp

import (
	"errors"
	"fmt"
)

// ErrDisconnected means the USB link failed; the session is unusable.
var ErrDisconnected = errors.New("mtp: device disconnected")

// ResponseError is a non-OK MTP response.
type ResponseError struct {
	Op   OpCode
	Code RespCode
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("mtp: %s failed: 0x%04x", opName(e.Op), uint16(e.Code))
}

// IsCode reports whether err is a ResponseError with the given code.
func IsCode(err error, code RespCode) bool {
	var re *ResponseError
	return errors.As(err, &re) && re.Code == code
}

func opName(op OpCode) string {
	switch op {
	case OpGetDeviceInfo:
		return "GetDeviceInfo"
	case OpOpenSession:
		return "OpenSession"
	case OpGetStorageIDs:
		return "GetStorageIDs"
	case OpGetStorageInfo:
		return "GetStorageInfo"
	case OpGetObjectHandles:
		return "GetObjectHandles"
	case OpGetObjectInfo:
		return "GetObjectInfo"
	case OpGetObject:
		return "GetObject"
	case OpGetThumb:
		return "GetThumb"
	case OpDeleteObject:
		return "DeleteObject"
	case OpSendObjectInfo:
		return "SendObjectInfo"
	case OpSendObject:
		return "SendObject"
	case OpMoveObject:
		return "MoveObject"
	case OpGetObjectPropValue:
		return "GetObjectPropValue"
	case OpSetObjectPropValue:
		return "SetObjectPropValue"
	case OpGetObjectPropList:
		return "GetObjectPropList"
	case OpGetPartialObject64:
		return "GetPartialObject64"
	case OpSendPartialObject:
		return "SendPartialObject"
	case OpTruncateObject:
		return "TruncateObject"
	case OpBeginEditObject:
		return "BeginEditObject"
	case OpEndEditObject:
		return "EndEditObject"
	}
	return fmt.Sprintf("op 0x%04x", uint16(op))
}
