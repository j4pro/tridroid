package mtp

import (
	"encoding/binary"
	"fmt"
)

// ContainerType identifies a USB-PTP bulk container.
type ContainerType uint16

const (
	ContainerCommand  ContainerType = 1
	ContainerData     ContainerType = 2
	ContainerResponse ContainerType = 3
	ContainerEvent    ContainerType = 4
)

// HeaderSize is the size of a bulk container header.
const HeaderSize = 12

// Header is the generic container header.
type Header struct {
	Length uint32
	Type   ContainerType
	Code   uint16
	TxID   uint32
}

// EncodeContainer builds a container with up to five uint32 parameters.
func EncodeContainer(t ContainerType, code uint16, tx uint32, params ...uint32) []byte {
	b := make([]byte, HeaderSize+4*len(params))
	binary.LittleEndian.PutUint32(b[0:], uint32(len(b)))
	binary.LittleEndian.PutUint16(b[4:], uint16(t))
	binary.LittleEndian.PutUint16(b[6:], code)
	binary.LittleEndian.PutUint32(b[8:], tx)
	for i, p := range params {
		binary.LittleEndian.PutUint32(b[HeaderSize+4*i:], p)
	}
	return b
}

// EncodeCommand builds a command container.
func EncodeCommand(code uint16, tx uint32, params ...uint32) []byte {
	return EncodeContainer(ContainerCommand, code, tx, params...)
}

// EncodeDataHeader builds the 12-byte header of a data container whose payload is n bytes.
// Payloads that do not fit a 32-bit length use 0xFFFFFFFF, as MTP specifies.
func EncodeDataHeader(code uint16, tx uint32, n int64) []byte {
	b := make([]byte, HeaderSize)
	l := uint64(n) + HeaderSize
	if l > 0xFFFFFFFF {
		l = 0xFFFFFFFF
	}
	binary.LittleEndian.PutUint32(b[0:], uint32(l))
	binary.LittleEndian.PutUint16(b[4:], uint16(ContainerData))
	binary.LittleEndian.PutUint16(b[6:], code)
	binary.LittleEndian.PutUint32(b[8:], tx)
	return b
}

// ParseHeader decodes a container header.
func ParseHeader(b []byte) (Header, error) {
	if len(b) < HeaderSize {
		return Header{}, fmt.Errorf("mtp: container header too short (%d bytes)", len(b))
	}
	return Header{
		Length: binary.LittleEndian.Uint32(b[0:]),
		Type:   ContainerType(binary.LittleEndian.Uint16(b[4:])),
		Code:   binary.LittleEndian.Uint16(b[6:]),
		TxID:   binary.LittleEndian.Uint32(b[8:]),
	}, nil
}

// ParseResponse decodes a response (or command) container and its parameters.
func ParseResponse(b []byte) (Header, []uint32, error) {
	h, err := ParseHeader(b)
	if err != nil {
		return h, nil, err
	}
	end := int(h.Length)
	if end > len(b) || end < HeaderSize {
		end = len(b)
	}
	var params []uint32
	for off := HeaderSize; off+4 <= end && len(params) < 5; off += 4 {
		params = append(params, binary.LittleEndian.Uint32(b[off:]))
	}
	return h, params, nil
}
