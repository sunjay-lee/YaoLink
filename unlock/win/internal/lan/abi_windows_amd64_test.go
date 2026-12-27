package lan

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Compile-time layout checks against MinGW-w64 12.0.0 netioapi.h on x64.
// No Windows APIs or network activity are involved in these checks.
var (
	_ [1352]byte = [unsafe.Sizeof(windows.MibIfRow2{})]byte{}
	_ [8]byte    = [unsafe.Offsetof(windows.MibIfRow2{}.InterfaceIndex)]byte{}
	_ [542]byte  = [unsafe.Offsetof(windows.MibIfRow2{}.Description)]byte{}
	_ [1056]byte = [unsafe.Offsetof(windows.MibIfRow2{}.PhysicalAddressLength)]byte{}
	_ [1060]byte = [unsafe.Offsetof(windows.MibIfRow2{}.PhysicalAddress)]byte{}
	_ [1128]byte = [unsafe.Offsetof(windows.MibIfRow2{}.Type)]byte{}
	_ [1132]byte = [unsafe.Offsetof(windows.MibIfRow2{}.TunnelType)]byte{}
	_ [1136]byte = [unsafe.Offsetof(windows.MibIfRow2{}.MediaType)]byte{}
	_ [1140]byte = [unsafe.Offsetof(windows.MibIfRow2{}.PhysicalMediumType)]byte{}
	_ [1144]byte = [unsafe.Offsetof(windows.MibIfRow2{}.AccessType)]byte{}
	_ [1148]byte = [unsafe.Offsetof(windows.MibIfRow2{}.DirectionType)]byte{}
	_ [1152]byte = [unsafe.Offsetof(windows.MibIfRow2{}.InterfaceAndOperStatusFlags)]byte{}
	_ [1156]byte = [unsafe.Offsetof(windows.MibIfRow2{}.OperStatus)]byte{}
	_ [1160]byte = [unsafe.Offsetof(windows.MibIfRow2{}.AdminStatus)]byte{}
	_ [1164]byte = [unsafe.Offsetof(windows.MibIfRow2{}.MediaConnectState)]byte{}
)

var (
	_ [28]byte  = [unsafe.Sizeof(windows.RawSockaddrInet{})]byte{}
	_ [28]byte  = [unsafe.Sizeof(windows.RawSockaddrInet6{})]byte{}
	_ [4]byte   = [unsafe.Offsetof(windows.RawSockaddrInet4{}.Addr)]byte{}
	_ [32]byte  = [unsafe.Sizeof(windows.IpAddressPrefix{})]byte{}
	_ [28]byte  = [unsafe.Offsetof(windows.IpAddressPrefix{}.PrefixLength)]byte{}
	_ [104]byte = [unsafe.Sizeof(windows.MibIpForwardRow2{})]byte{}
	_ [8]byte   = [unsafe.Offsetof(windows.MibIpForwardRow2{}.InterfaceIndex)]byte{}
	_ [12]byte  = [unsafe.Offsetof(windows.MibIpForwardRow2{}.DestinationPrefix)]byte{}
	_ [44]byte  = [unsafe.Offsetof(windows.MibIpForwardRow2{}.NextHop)]byte{}
	_ [8]byte   = [unsafe.Offsetof(windows.MibIpForwardTable2{}.Table)]byte{}
	_ [80]byte  = [unsafe.Sizeof(windows.MibUnicastIpAddressRow{})]byte{}
	_ [32]byte  = [unsafe.Offsetof(windows.MibUnicastIpAddressRow{}.InterfaceLuid)]byte{}
	_ [40]byte  = [unsafe.Offsetof(windows.MibUnicastIpAddressRow{}.InterfaceIndex)]byte{}
	_ [60]byte  = [unsafe.Offsetof(windows.MibUnicastIpAddressRow{}.OnLinkPrefixLength)]byte{}
	_ [61]byte  = [unsafe.Offsetof(windows.MibUnicastIpAddressRow{}.SkipAsSource)]byte{}
	_ [64]byte  = [unsafe.Offsetof(windows.MibUnicastIpAddressRow{}.DadState)]byte{}
	_ [8]byte   = [unsafe.Offsetof(windows.MibUnicastIpAddressTable{}.Table)]byte{}
)
