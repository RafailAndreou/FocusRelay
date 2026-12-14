package main

import (
	"debug/pe"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

func imageProduct(path string) (productInfo, error) {
	var out productInfo
	image, e := pe.Open(path)
	if e != nil {
		return out, e
	}
	var subsystem uint16
	switch header := image.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		subsystem = header.Subsystem
	case *pe.OptionalHeader32:
		subsystem = header.Subsystem
	}
	image.Close()
	if subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || image.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return out, errors.New("Expected a desktop application image.")
	}

	size, e := windows.GetFileVersionInfoSize(path, nil)
	if e != nil || size < 4 || size > 2<<20 {
		return out, errors.New("No usable product metadata")
	}
	buf := make([]byte, size)
	block := unsafe.Pointer(&buf[0])
	if e = windows.GetFileVersionInfo(path, 0, size, block); e != nil {
		return out, e
	}
	var ptr unsafe.Pointer
	var n uint32
	if e = windows.VerQueryValue(block, `\VarFileInfo\Translation`, unsafe.Pointer(&ptr), &n); e != nil || ptr == nil || n < 4 {
		return out, errors.New("No version translation")
	}
	lang := *(*[2]uint16)(ptr)
	prefix := fmt.Sprintf(`\StringFileInfo\%04x%04x\`, lang[0], lang[1])
	read := func(key string) string {
		var p *uint16
		var length uint32
		if windows.VerQueryValue(block, prefix+key, unsafe.Pointer(&p), &length) != nil || p == nil || length < 1 || length > 256 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(p, length))
	}
	return productInfo{read("ProductName"), read("CompanyName"), read("OriginalFilename"), read("FileDescription")}, nil
}
