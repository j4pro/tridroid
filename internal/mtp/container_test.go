package mtp

import "testing"

func TestEncodeCommand(t *testing.T) {
	b := EncodeCommand(0x1002, 7, 1)
	if len(b) != 16 {
		t.Fatalf("len %d", len(b))
	}
	h, err := ParseHeader(b)
	if err != nil {
		t.Fatal(err)
	}
	if h.Length != 16 || h.Type != ContainerCommand || h.Code != 0x1002 || h.TxID != 7 {
		t.Fatalf("header %+v", h)
	}
	if p := NewDecoder(b[HeaderSize:]).U32(); p != 1 {
		t.Fatalf("param %d", p)
	}
}

func TestParseResponse(t *testing.T) {
	b := EncodeContainer(ContainerResponse, uint16(RespOK), 3, 10, 20)
	h, params, err := ParseResponse(b)
	if err != nil || h.Code != uint16(RespOK) || h.TxID != 3 || len(params) != 2 || params[1] != 20 {
		t.Fatalf("h=%+v params=%v err=%v", h, params, err)
	}
}

func TestParseHeader_Short(t *testing.T) {
	if _, err := ParseHeader([]byte{1, 2}); err == nil {
		t.Fatal("want error")
	}
}
