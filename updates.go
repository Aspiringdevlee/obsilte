package main

import (
	"context"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type UpdateService struct {
	app     *application.App
	enabled bool
}

type UpdateInfo struct {
	Enabled   bool   `json:"enabled"`
	Available bool   `json:"available"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
}

func (u *UpdateService) Version() string {
	return currentVersion
}

func (u *UpdateService) Check() (UpdateInfo, error) {
	info := UpdateInfo{Enabled: u.enabled, Current: currentVersion}
	if !u.enabled {
		return info, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rel, err := u.app.Updater.Check(ctx)
	if err != nil {
		return info, err
	}
	if rel != nil {
		info.Available = true
		info.Latest = rel.Version
	}
	return info, nil
}

func (u *UpdateService) Install() {
	if !u.enabled {
		return
	}
	go func() {
		if err := u.app.Updater.CheckAndInstall(context.Background()); err != nil {
			u.app.Event.Emit("app:error", "update: "+err.Error())
		}
	}()
}

func (u *UpdateService) backgroundCheck() {
	if !u.enabled {
		return
	}
	time.Sleep(3 * time.Second)
	if info, err := u.Check(); err == nil && info.Available {
		u.app.Event.Emit("update:available", info.Latest)
	}
}
