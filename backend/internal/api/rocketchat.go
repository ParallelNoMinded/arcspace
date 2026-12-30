package api

import (
	"arcspace/backend/internal/rocketchat"
)

// Клиент Rocket Chat вынесен в internal/rocketchat (ADR-068, B1 MR-5);
// здесь — алиасы типов и обёртки для совместимости вызовов из internal/api.

// RocketChatConfig — настройки из окружения (ROCKETCHAT_*).
type RocketChatConfig = rocketchat.Config

// rcThread — тред Rocket Chat (голова и ответы).
type rcThread = rocketchat.Thread

// RocketChatConfigFromEnv читает настройки из окружения.
func RocketChatConfigFromEnv() RocketChatConfig { return rocketchat.ConfigFromEnv() }

// parseRCThreadRef — id треда из ссылки на сообщение или самого id.
func parseRCThreadRef(ref string) (string, error) { return rocketchat.ParseThreadRef(ref) }

// newRocketChatClient — клиент Rocket Chat.
func newRocketChatClient(cfg RocketChatConfig) *rocketchat.Client { return rocketchat.NewClient(cfg) }
