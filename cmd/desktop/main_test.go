//go:build desktop && darwin

package main

import (
	"errors"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type fakeNotifications struct {
	granted          bool
	authErr, sendErr error
	sent             notifications.NotificationOptions
}

func (f *fakeNotifications) RequestNotificationAuthorization() (bool, error) {
	return f.granted, f.authErr
}
func (f *fakeNotifications) SendNotification(o notifications.NotificationOptions) error {
	f.sent = o
	return f.sendErr
}

func TestNotificationDelivery(t *testing.T) {
	failure := errors.New("failed")
	for name, f := range map[string]*fakeNotifications{
		"denied":              {},
		"authorization error": {authErr: failure},
		"send error":          {granted: true, sendErr: failure},
		"accepted":            {granted: true},
	} {
		t.Run(name, func(t *testing.T) {
			err := deliver(f, "test")
			if (err == nil) != (name == "accepted") {
				t.Fatal(err)
			}
			if !f.granted && f.sent.ID != "" {
				t.Fatal("sent without permission")
			}
			if f.granted && (f.sent.Body != "test" || f.sent.Title != "OCI Watch" || f.sent.ID == "") {
				t.Fatal(f.sent)
			}
		})
	}
}

func TestReleaseIgnoresCheckoutLocation(t *testing.T) {
	exe := "/tmp/untrusted/bin/OCI Watch.app/Contents/MacOS/oci-watch-desktop"
	if root := desktopRoot(exe, "/settings"); root != "/settings/oci-watch" {
		t.Fatal(root)
	}
}
