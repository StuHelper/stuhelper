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
	"github.com/StuHelper/stuhelper/backend/pkg/testoidc"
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
	if _, err = owner.Exec(ctx, `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by) SELECT 'east','catalog.my_schedule_enabled','true',1,id FROM identity.users WHERE username='admin'`); err != nil {
		return err
	}
	c.DatabaseURL, c.DevSeed = db.Runtime, false
	runtime, err := app.Open(ctx, db.Runtime)
	if err != nil {
		return err
	}
	defer runtime.Close()
	server := httptest.NewUnstartedServer(nil)
	defer server.Close()
	c.OIDCRedirectURL = "http://" + server.Listener.Addr().String() + "/api/v1/auth/oidc/callback"
	c.OIDCClientID, c.OIDCClientSecret = "mobile", rand.Text()
	issuer, err := testoidc.Start(testoidc.Config{ClientID: c.OIDCClientID, Secret: c.OIDCClientSecret, RedirectURL: c.OIDCRedirectURL, Subject: "student"})
	if err != nil {
		return err
	}
	defer issuer.Close()
	c.OIDCIssuer = issuer.URL
	c.MobileRedirectURIs = "org.stuhelper.app://auth/callback"
	handler, err := b.Build(c, runtime)
	if err != nil {
		return err
	}
	server.Config.Handler = handler
	server.Start()
	fmt.Println(server.URL)
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}
