package resources

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
)

func verifyLicense(ctx context.Context, tx pgx.Tx, origin, version, digest string) error {
	if origin != "original" {
		if version != "" || digest != "" {
			return app.Invalid()
		}
		return nil
	}
	v, err := app.ResolveLegalVersion(ctx, tx, "upload-license")
	if err != nil {
		return err
	}
	if v.Version != version || v.Digest != digest {
		return app.NewError(409, "conflict", "Confirm the current upload license")
	}
	return nil
}

func meetsProtection(access, class string, encrypted bool) bool {
	switch class {
	case objectstore.ProtectionStandard:
		return access == "public"
	case objectstore.ProtectionRestricted:
		return encrypted && (access == "public" || access == "restricted")
	}
	return false
}

// The resource lock serializes edits. Re-read and lock the exact files and
// version when submitting and again when a moderator publishes it.
func validateVersion(ctx context.Context, tx pgx.Tx, version string) ([]sqlc.ResourceSubmissionFilesRow, error) {
	rows, err := sqlc.New(tx).ResourceSubmissionFiles(ctx, version)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, app.Invalid()
	}
	v := rows[0]
	if err := verifyLicense(ctx, tx, v.OriginKind, v.UploadLicenseVersion, v.UploadLicenseDigest); err != nil {
		return nil, err
	}
	if v.OriginKind == "original" && !v.UploadLicenseConfirmedAt.Valid {
		return nil, app.Conflict()
	}
	for _, file := range rows {
		if file.State != "active" || file.BlobState != "ready" || !meetsProtection(file.Access, file.ProtectionClass, file.Encrypted) {
			return nil, app.Invalid()
		}
	}
	return rows, nil
}
