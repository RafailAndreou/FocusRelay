package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func scheduleFileID(c choice) (string, error) {
	s, e := os.Stat(c.path)
	if e != nil || !os.SameFile(c.file, s) {
		return "", errors.New("changed image")
	}
	id := s.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d/%d/%d/%d", id.Dev, id.Ino, s.Size(), s.ModTime().UnixNano()), nil
}
