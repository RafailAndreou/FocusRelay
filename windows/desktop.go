package main

import (
	"os"
	"strings"
)

type choice struct {
	label, path string
	file        os.FileInfo
	checked     bool
}
type desktopSession struct {
	id      string
	choices []choice
}

func (d desktopSession) matches(s Status, now int64, path string, file os.FileInfo) bool {
	if !s.Active || s.ID != d.id || now < s.Start || now >= s.End || file == nil {
		return false
	}
	for _, c := range d.choices {
		if c.checked && c.file != nil && strings.EqualFold(c.path, path) && os.SameFile(c.file, file) {
			return true
		}
	}
	return false
}
