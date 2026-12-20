package common

import (
	"os"

	"github.com/winezer0/opensca/v3/opensca/logs"
)

// Empty base selects the operating system temporary directory.
const tempdir = ""

func MkdirTemp(pattern string) string {
	tmp, err := os.MkdirTemp(tempdir, pattern)
	if err != nil {
		logs.Warn(err)
	}
	return tmp
}

func CreateTemp(pattern string) *os.File {
	tempf, err := os.CreateTemp(tempdir, pattern)
	if err != nil {
		logs.Warn(err)
	}
	return tempf
}
