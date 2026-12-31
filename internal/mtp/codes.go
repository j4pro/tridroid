package mtp

// OpCode is a PTP/MTP operation code.
type OpCode uint16

// RespCode is a PTP/MTP response code.
type RespCode uint16

// FormatCode is an MTP object format code.
type FormatCode uint16

// PropCode is an MTP object property code.
type PropCode uint16

const (
	OpGetDeviceInfo      OpCode = 0x1001
	OpOpenSession        OpCode = 0x1002
	OpCloseSession       OpCode = 0x1003
	OpGetStorageIDs      OpCode = 0x1004
	OpGetStorageInfo     OpCode = 0x1005
	OpGetObjectHandles   OpCode = 0x1007
	OpGetObjectInfo      OpCode = 0x1008
	OpGetObject          OpCode = 0x1009
	OpGetThumb           OpCode = 0x100A
	OpDeleteObject       OpCode = 0x100B
	OpSendObjectInfo     OpCode = 0x100C
	OpSendObject         OpCode = 0x100D
	OpMoveObject         OpCode = 0x1019
	OpGetObjectPropValue OpCode = 0x9803
	OpSetObjectPropValue OpCode = 0x9804
	OpGetObjectPropList  OpCode = 0x9805
	OpGetPartialObject64 OpCode = 0x95C1
	OpSendPartialObject  OpCode = 0x95C2
	OpTruncateObject     OpCode = 0x95C3
	OpBeginEditObject    OpCode = 0x95C4
	OpEndEditObject      OpCode = 0x95C5
)

const (
	RespOK                    RespCode = 0x2001
	RespGeneralError          RespCode = 0x2002
	RespOperationNotSupported RespCode = 0x2005
	RespInvalidObjectHandle   RespCode = 0x2009
	RespAccessDenied          RespCode = 0x200F
	RespStoreNotAvailable     RespCode = 0x2013
	RespDeviceBusy            RespCode = 0x2019
	RespInvalidParentObject   RespCode = 0x201A
	RespInvalidParameter      RespCode = 0x201D
	RespSessionAlreadyOpen    RespCode = 0x201E
	RespSessionNotOpen        RespCode = 0x2003
	RespInvalidStorageID      RespCode = 0x2008
)

const (
	FormatUndefined   FormatCode = 0x3000
	FormatAssociation FormatCode = 0x3001
)

const (
	PropStorageID      PropCode = 0xDC01
	PropObjectFormat   PropCode = 0xDC02
	PropObjectSize     PropCode = 0xDC04
	PropObjectFileName PropCode = 0xDC07
	PropDateModified   PropCode = 0xDC09
	PropParentObject   PropCode = 0xDC0B
	PropName           PropCode = 0xDC44
)

// Data type codes used in property datasets.
const (
	TypeInt8    uint16 = 0x0001
	TypeUint8   uint16 = 0x0002
	TypeInt16   uint16 = 0x0003
	TypeUint16  uint16 = 0x0004
	TypeInt32   uint16 = 0x0005
	TypeUint32  uint16 = 0x0006
	TypeInt64   uint16 = 0x0007
	TypeUint64  uint16 = 0x0008
	TypeInt128  uint16 = 0x0009
	TypeUint128 uint16 = 0x000A
	TypeString  uint16 = 0xFFFF
)

// Special handle / storage values.
const (
	StorageAll   uint32 = 0xFFFFFFFF
	ParentRoot   uint32 = 0xFFFFFFFF
	AllProps     uint32 = 0xFFFFFFFF
	AssocGeneric uint16 = 0x0001
)
