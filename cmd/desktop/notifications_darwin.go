//go:build desktop

package main

import (
	"context"
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"log"
	"sync"
	"time"
)

// Keep authorization prompts off the UI and monitoring threads.
func desktopNotifications(app *application.App) func(string, bool) {
	service := notifications.New()
	initErr := service.ServiceStartup(context.Background(), application.ServiceOptions{})
	var mu sync.Mutex
	return func(message string, test bool) {
		go func() {
			mu.Lock()
			err := initErr
			if err == nil {
				err = deliver(service, message)
			}
			mu.Unlock()
			result := "macOS 已接受测试通知。如果没有横幅，请查看通知中心，并检查 OCI Watch 的横幅设置和专注模式。"
			if err != nil {
				result = err.Error()
				log.Print(result)
			}
			if test {
				app.Dialog.Info().SetTitle("OCI Watch · 通知测试").SetMessage(result).Show()
			}
		}()
	}
}

type notificationSender interface {
	RequestNotificationAuthorization() (bool, error)
	SendNotification(notifications.NotificationOptions) error
}

func deliver(sender notificationSender, message string) error {
	granted, err := sender.RequestNotificationAuthorization()
	if err != nil {
		return fmt.Errorf("申请通知权限失败：%w", err)
	}
	if !granted {
		return fmt.Errorf("通知权限未开启。请前往「系统设置 → 通知 → OCI Watch」打开「允许通知」，然后重新测试。")
	}
	if err := sender.SendNotification(notifications.NotificationOptions{ID: fmt.Sprint(time.Now().UnixNano()), Title: "OCI Watch", Body: message}); err != nil {
		return fmt.Errorf("发送通知失败：%w", err)
	}
	return nil
}
