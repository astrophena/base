// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package tgbot_test

import (
	"context"
	"fmt"
	"log"
	"os"

	"go.astrophena.name/base/tgbot"
)

func ExampleClient_Send() {
	bot := tgbot.New(tgbot.Config{
		Token: os.Getenv("TELEGRAM_BOT_TOKEN"),
	})
	ids, err := bot.Send(context.Background(), tgbot.Message{
		ChatID: "@announcements",
		Text:   "**Backup complete.**",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ids)
}
