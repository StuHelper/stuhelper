// Command miniprogram serves a disposable, migrated PG18 fixture until stdin closes.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

func main() {
	if err := serve(); err != nil {
		log.Fatal(err)
	}
}
func serve() error {
	ctx := context.Background()
	db, stop, err := testpg.Start(ctx)
	if err != nil {
		return err
	}
	defer stop()
	storage, err := os.MkdirTemp("", "stuhelper-mp-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(storage) }()
	secret := rand.Text()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/sns/jscode2session" || q.Get("secret") != secret || q.Get("js_code") != "synthetic" {
			http.Error(w, "invalid exchange", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"openid":"synthetic","session_key":"discard"}`)
	}))
	defer provider.Close()
	b := app.New()
	c := app.Config{Origins: provider.URL, WechatAPIBase: provider.URL, WechatAppID: "example", WechatAppSecret: secret, LocalAuth: true, DevSeed: true, CursorKey: rand.Text() + rand.Text(), StorageRoot: storage, RuntimeRole: db.Role, DatabaseURL: db.Owner}
	if err = b.Migrate(ctx, c); err != nil {
		return err
	}
	owner, err := app.Open(ctx, db.Owner)
	if err != nil {
		return err
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, b.PrintGrants(c)); err != nil {
		return err
	}
	c.DatabaseURL, c.DevSeed = db.Runtime, false
	runtime, err := app.Open(ctx, db.Runtime)
	if err != nil {
		return err
	}
	defer runtime.Close()
	handler, err := b.Build(c, runtime)
	if err != nil {
		return err
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	fmt.Println(server.URL)
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}
