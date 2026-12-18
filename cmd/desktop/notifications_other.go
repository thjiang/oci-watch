//go:build desktop && !darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func desktopNotifications(*application.App) func(string, bool) { return func(string, bool) {} }
