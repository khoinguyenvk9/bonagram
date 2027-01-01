//go:build !darwin

package main

import (
	"os"
	"runtime"
)

const (
	zoneStream = ":Zone.Identifier" // an NTFS stream of the file
	zoneMark   = "[ZoneTransfer]\r\nZoneId=3\r\n"
)

// markReceived marks a downloaded file as coming from the internet, as browsers do, so that SmartScreen checks a
// program before it runs and Office opens a document in Protected View. Linux has no such mark.
func markReceived(path string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	return os.WriteFile(path+zoneStream, []byte(zoneMark), 0o600)
}
