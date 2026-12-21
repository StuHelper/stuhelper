-- name: StorageUsage :one
SELECT count(*) AS blobs,coalesce(sum(size_bytes),0)::bigint AS bytes FROM core.media_blobs
    WHERE storage_driver=sqlc.arg(driver)::text AND state='ready';
