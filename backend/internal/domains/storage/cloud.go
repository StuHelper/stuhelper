package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	cos "github.com/tencentyun/cos-go-sdk-v5"
)

type bucket struct {
	bucket *string
	s      *s3.Client
	c      *cos.Client
}

func newS3(env func(string) string) *bucket {
	o := s3.Options{HTTPClient: client(), Region: env("REGION"), Credentials: credentials.NewStaticCredentialsProvider(env("ACCESS_KEY"), env("SECRET_KEY"), ""), UsePathStyle: env("PATH_STYLE") == "true", RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired}
	if ep := env("ENDPOINT"); ep != "" {
		o.BaseEndpoint = &ep
	}
	return &bucket{bucket: aws.String(env("BUCKET")), s: s3.New(o)}
}
func newCOS(u *url.URL, id, secret string) *bucket {
	hc := client()
	hc.Transport = &cos.AuthorizationTransport{SecretID: id, SecretKey: secret, Transport: hc.Transport}
	c := cos.NewClient(&cos.BaseURL{BucketURL: u}, hc)
	c.Conf.EnableCRC = true
	return &bucket{c: c}
}
func (b *bucket) Kind() string {
	if b.c != nil {
		return "cos"
	}
	return "s3"
}
func (b *bucket) cloudError(op string, err error) error {
	if err == nil {
		return nil
	}
	var e interface{ HTTPStatusCode() int }
	var ce *cos.ErrorResponse
	status := 0
	if errors.As(err, &e) {
		status = e.HTTPStatusCode()
	} else if errors.As(err, &ce) && ce.Response != nil {
		status = ce.Response.StatusCode
	}
	if status == 404 {
		return ErrNotFound
	}
	return diagnose(b.Kind(), op, "upstream_error", status, err)
}
func (b *bucket) HealthCheck(ctx context.Context) (err error) {
	defer wrap(ctx, b.Kind(), "healthcheck", &err)

	if b.c != nil {
		_, err := b.c.Bucket.Head(ctx)
		return b.cloudError("healthcheck", err)
	}
	_, err = b.s.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: b.bucket})
	return b.cloudError("healthcheck", err)
}
func (b *bucket) Put(ctx context.Context, k string, f *os.File) (err error) {
	defer wrap(ctx, b.Kind(), "put", &err)

	if !valid(k) {
		return ErrKey
	}
	if b.c != nil {
		_, _, err := b.c.Object.Upload(ctx, k, f.Name(), &cos.MultiUploadOptions{PartSize: 8, ThreadPoolSize: 2})
		return b.cloudError("put", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	const chunk = 8 << 20
	if stat.Size() <= chunk {
		_, err = b.s.PutObject(ctx, &s3.PutObjectInput{Bucket: b.bucket, Key: &k, Body: f})
		return b.cloudError("put", err)
	}
	up, err := b.s.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: b.bucket, Key: &k})
	if err != nil {
		return b.cloudError("put", err)
	}
	done := false
	defer func() {
		if !done {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			_, _ = b.s.AbortMultipartUpload(cleanup, &s3.AbortMultipartUploadInput{Bucket: b.bucket, Key: &k, UploadId: up.UploadId})
		}
	}()
	parts := []types.CompletedPart{}
	for start := int64(0); start < stat.Size(); start += chunk {
		n := int32(len(parts) + 1)
		part, err := b.s.UploadPart(ctx, &s3.UploadPartInput{Bucket: b.bucket, Key: &k, UploadId: up.UploadId, PartNumber: &n, Body: io.NewSectionReader(f, start, min(chunk, stat.Size()-start))})
		if err != nil {
			return b.cloudError("put", err)
		}
		parts = append(parts, types.CompletedPart{PartNumber: &n, ETag: part.ETag})
	}
	_, err = b.s.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: b.bucket, Key: &k, UploadId: up.UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: parts}})
	done = err == nil
	return b.cloudError("put", err)

}
func (b *bucket) Stat(ctx context.Context, k string) (size int64, err error) {
	defer wrap(ctx, b.Kind(), "stat", &err)

	if !valid(k) {
		return 0, ErrKey
	}
	if b.c != nil {
		r, err := b.c.Object.Head(ctx, k, nil)
		if err != nil {
			return 0, b.cloudError("stat", err)
		}
		return strconv.ParseInt(r.Header.Get("Content-Length"), 10, 64)
	}
	r, err := b.s.HeadObject(ctx, &s3.HeadObjectInput{Bucket: b.bucket, Key: &k})
	if err != nil {
		return 0, b.cloudError("stat", err)
	}
	return aws.ToInt64(r.ContentLength), nil
}
func (b *bucket) Delete(ctx context.Context, k string) (err error) {
	defer wrap(ctx, b.Kind(), "delete", &err)

	if !valid(k) {
		return ErrKey
	}
	if b.c != nil {
		_, err := b.c.Object.Delete(ctx, k)
		return b.cloudError("delete", err)
	}
	_, err = b.s.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: b.bucket, Key: &k})
	return b.cloudError("delete", err)
}
func (b *bucket) Open(ctx context.Context, k string) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "open", &err)

	return b.read(ctx, k, "")
}
func (b *bucket) OpenRange(ctx context.Context, k string, start, n int64) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "openrange", &err)

	if start < 0 || n < 1 {
		return nil, ErrKey
	}
	return b.read(ctx, k, fmt.Sprintf("bytes=%d-%d", start, start+n-1))
}
func checkRange(driver string, body io.ReadCloser, requested, received string) (io.ReadCloser, error) {
	if requested != "" && !strings.HasPrefix(received, strings.Replace(requested, "=", " ", 1)+"/") {
		_ = body.Close()
		return nil, diagnose(driver, "open_range", "range_mismatch", 0, ErrStorage)
	}
	return body, nil
}
func (b *bucket) read(ctx context.Context, k, span string) (io.ReadCloser, error) {
	if !valid(k) {
		return nil, ErrKey
	}
	if b.c != nil {
		r, err := b.c.Object.Get(ctx, k, &cos.ObjectGetOptions{Range: span})
		if err != nil {
			return nil, b.cloudError("read", err)
		}
		return checkRange(b.Kind(), r.Body, span, r.Header.Get("Content-Range"))
	}
	in := &s3.GetObjectInput{Bucket: b.bucket, Key: &k}
	if span != "" {
		in.Range = &span
	}
	r, err := b.s.GetObject(ctx, in)
	if err != nil {
		return nil, b.cloudError("read", err)
	}
	return checkRange(b.Kind(), r.Body, span, aws.ToString(r.ContentRange))
}

// SignedDownload is an optional driver capability. Bind the attachment
// disposition and cache policy to the same short-lived GET as the object key.
func (b *bucket) SignedDownload(ctx context.Context, key, name string) (string, error) {
	if !valid(key) {
		return "", ErrKey
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	const lifetime = time.Minute
	if b.c != nil {
		values := url.Values{"response-content-disposition": {disposition}, "response-cache-control": {"no-store"}}
		u, err := b.c.Object.GetPresignedURL2(ctx, http.MethodGet, key, lifetime, &cos.PresignedURLOptions{Query: &values})
		if err != nil {
			return "", b.cloudError("sign", err)
		}
		return u.String(), nil
	}
	req, err := s3.NewPresignClient(b.s).PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: b.bucket, Key: &key, ResponseContentDisposition: &disposition, ResponseCacheControl: aws.String("no-store"),
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", b.cloudError("sign", err)
	}
	return req.URL, nil
}
