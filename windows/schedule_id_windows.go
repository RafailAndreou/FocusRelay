package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func scheduleFileID(c choice) (string, error) {
	f, e := os.Open(c.path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !os.SameFile(c.file, s) {
		return "", errors.New("changed image")
	}
	var id syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &id); e != nil {
		return "", e
	}
	return fmt.Sprintf("%d/%d/%d/%d/%d", id.VolumeSerialNumber, id.FileIndexHigh, id.FileIndexLow, s.Size(), s.ModTime().UnixNano()), nil
}
