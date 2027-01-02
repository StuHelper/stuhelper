package auth

import (
	"context"
	"crypto/rand"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	accessSeconds  = 30 * 60
	refreshSeconds = 30 * 24 * 60 * 60
)

type TokenPair struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
}

type Device struct {
	ClientKind  string `json:"client_kind" enum:"native,miniprogram"`
	DeviceLabel string `json:"device_label,omitempty" maxLength:"80"`
}

func (s Service) Bearer(ctx context.Context, uid string, device Device, family pgtype.UUID) (TokenPair, error) {
	pair := TokenPair{AccessToken: rand.Text(), RefreshToken: rand.Text(), TokenType: "Bearer"}
	life, err := s.Q.CreateBearer(ctx, sqlc.CreateBearerParams{
		Uid: uid, GrantRef: s.Grant, IdleUs: s.IdleUs, AbsoluteUs: s.AbsoluteUs, ClientKind: device.ClientKind, DeviceLabel: strings.TrimSpace(device.DeviceLabel),
		TokenHash: Digest(pair.AccessToken), RefreshHash: Digest(pair.RefreshToken), Family: family,
		AccessSeconds: accessSeconds, RefreshSeconds: refreshSeconds,
	})
	if err != nil {
		return TokenPair{}, err
	}
	pair.ExpiresIn = int(life.AccessLife)
	pair.RefreshExpiresIn = int(life.RefreshLife)
	return pair, nil
}
