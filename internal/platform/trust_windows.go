package platform

import (
	"errors"
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("配置为空")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
func Adapter(name string, subnet *net.IPNet) string {
	size := uint32(16384)
	for i := 0; i < 3; i++ {
		b := make([]byte, size)
		a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0]))
		e := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, a, &size)
		if e == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if e != nil {
			return ""
		}
		for ; a != nil; a = a.Next {
			if windows.UTF16PtrToString(a.FriendlyName) != name || a.AdapterName == nil || a.PhysicalAddressLength < 1 {
				continue
			}
			for g := a.FirstGatewayAddress; g != nil; g = g.Next {
				if ip := g.Address.IP().To4(); ip != nil && !ip.IsUnspecified() {
					return fmt.Sprintf("%s/%x/%s/%s/%s", windows.BytePtrToString(a.AdapterName), a.PhysicalAddress, a.NetworkGuid.String(), ip, subnet.IP.Mask(subnet.Mask).String()+"/"+subnet.Mask.String())
				}
			}
		}
		return ""
	}
	return ""
}
