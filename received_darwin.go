package main

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

const (
	quarantineAttr  = "com.apple.quarantine"
	quarantineFlags = "0081" // downloaded, not yet approved by the user: what browsers write
)

// markReceived marks a downloaded file as coming from the internet, as browsers do, so that Gatekeeper checks a
// program in it before its first run.
func markReceived(path string) error {
	v := fmt.Sprintf("%s;%x;bonagram;", quarantineFlags, time.Now().Unix())
	return unix.Setxattr(path, quarantineAttr, []byte(v), 0)
}
