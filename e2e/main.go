// Command e2e provisions a disposable PG18 database for the browser suite.
package main

import (
	"context"
	"crypto/rand"
	"log"
	"os"
	"os/exec"

	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	d, stop, err := testpg.Start(ctx)
	if err != nil {
		return err
	}
	defer stop()
	cmd := func(sub string) *exec.Cmd {
		c := exec.Command("bin/server", sub)
		c.Env = append(os.Environ(), "DATABASE_URL="+d.Owner, "STUHELPER_DEV_SEED=1", "STUHELPER_ORIGINS=http://127.0.0.1:4311,http://127.0.0.1:4312", "STUHELPER_RUNTIME_ROLE="+d.Role)
		c.Stderr = os.Stderr
		return c
	}
	if err = cmd("migrate").Run(); err != nil {
		return err
	}
	sql, err := cmd("print-grants").Output()
	if err != nil {
		return err
	}
	p, err := app.Open(ctx, d.Owner)
	if err != nil {
		return err
	}
	defer p.Close()
	if _, err = p.Exec(ctx, string(sql)); err != nil {
		return err
	}
	test := exec.Command("pnpm", "exec", "playwright", "test", "--config", "e2e/playwright.config.mjs")
	test.Env = append(os.Environ(), "DATABASE_URL="+d.Runtime, "STUHELPER_DEV_SEED=0", "STUHELPER_LOCAL_AUTH=1", "STUHELPER_RUNTIME_ROLE="+d.Role, "STUHELPER_CURSOR_KEY="+rand.Text()+rand.Text(),
		"STUHELPER_ORIGINS=http://127.0.0.1:4311,http://127.0.0.1:4312",
		"STUHELPER_ADDR=127.0.0.1:4310", "API_TARGET=http://127.0.0.1:4310")
	test.Stdout, test.Stderr = os.Stdout, os.Stderr
	if err = test.Run(); err != nil {
		return err
	}
	var ok bool
	err = p.QueryRow(ctx, `SELECT EXISTS(SELECT FROM platform.policies WHERE key='reviews.default_moderation_mode' AND value='"pending"'::jsonb)
 AND EXISTS(SELECT FROM platform.audit_logs WHERE target_id='reviews.default_moderation_mode' AND after_value='"pending"'::jsonb)
 AND EXISTS(SELECT FROM identity.sessions WHERE revoked_at IS NOT NULL)`).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrInvalid
	}
	log.Print("PG18 confirmed policy, audit and revoked session")
	return nil
}
