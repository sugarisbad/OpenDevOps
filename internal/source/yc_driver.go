package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	ycFolders    = "https://resource-manager.api.cloud.yandex.net/resource-manager/v1/folders/"
	ycImages     = "https://compute.api.cloud.yandex.net/compute/v1/images"
	ycOperations = "https://operation.api.cloud.yandex.net/operations/"
	ycUbuntu     = "ubuntu-2204-lts"
)

var (
	// ErrYCRejected applies only to a direct rejection of this create POST.
	// It cannot resolve an ambiguous earlier submission of the same key.
	ErrYCRejected = errors.New("Yandex Cloud rejected the create request")

	ycResourceID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	ycUUID       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	ycBearer     = regexp.MustCompile(`^[a-zA-Z0-9._~+/-]+=*$`)

	// One direct RoundTrip per submission: no redirects, proxy overrides or
	// transparent retries on reused connections, even with Idempotency-Key.
	ycTransport = &http.Transport{
		DialContext:            (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:    10 * time.Second,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 64 << 10,
	}
)

// YCDriver holds one validated scope. The IAM token lives only in memory.
type YCDriver struct {
	spec       ClusterSpec
	cloudID    string
	imageID    string
	publicKey  string
	token      string
	transport  http.RoundTripper
	deleteOnly bool
}

func OpenYC(ctx context.Context, s ClusterSpec) (*YCDriver, error) {
	return OpenYCPinned(ctx, s, "")
}

// OpenYCPinned resolves the image family only once, on an unpinned K3s run.
func OpenYCPinned(ctx context.Context, s ClusterSpec, imageID string) (*YCDriver, error) {
	return openYC(ctx, s, imageID, false, ycTransport)
}

// OpenYCForDelete needs the saved spec, but no SSH files or boot image.
func OpenYCForDelete(ctx context.Context, s ClusterSpec) (*YCDriver, error) {
	return openYC(ctx, s, "", true, ycTransport)
}

func openYC(ctx context.Context, s ClusterSpec, imageID string, deleteOnly bool, transport http.RoundTripper) (*YCDriver, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if imageID != "" && (s.Mode != "k3s" || !ycResourceID.MatchString(imageID)) {
		return nil, errors.New("invalid Yandex Cloud image ID")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := &YCDriver{spec: s, transport: transport, deleteOnly: deleteOnly}
	var err error
	if !deleteOnly && s.Mode == "k3s" {
		d.publicKey, err = ycReadPublicKey(s.PublicKey)
		if err != nil {
			return nil, err
		}
	}
	d.token, err = ycIAMToken(ctx, s)
	if err != nil {
		return nil, err
	}
	var folder struct{ ID, CloudID, Status string }
	if err := d.get(ctx, ycFolders+s.Folder, &folder); err != nil {
		return nil, fmt.Errorf("check Yandex Cloud folder: %w", err)
	}
	if folder.ID != s.Folder || folder.Status != "ACTIVE" || !ycResourceID.MatchString(folder.CloudID) {
		return nil, errors.New("Yandex Cloud did not confirm the selected active folder")
	}
	d.cloudID = folder.CloudID
	if !deleteOnly && s.Mode == "k3s" {
		endpoint := ycImages + ":latestByFamily?folderId=standard-images&family=" + ycUbuntu
		if imageID != "" {
			endpoint = ycImages + "/" + imageID
		}
		var image struct{ ID, FolderID, Family, Status string }
		if err := d.get(ctx, endpoint, &image); err != nil {
			return nil, fmt.Errorf("check Ubuntu boot image: %w", err)
		}
		if !ycResourceID.MatchString(image.ID) || (imageID != "" && image.ID != imageID) ||
			image.FolderID != "standard-images" || image.Family != ycUbuntu || image.Status != "READY" {
			return nil, errors.New("Yandex Cloud did not confirm a ready standard Ubuntu image")
		}
		d.imageID = image.ID
	}
	return d, nil
}

func ycIAMToken(ctx context.Context, s ClusterSpec) (string, error) {
	out, err := bootstrapRun(ctx, 30*time.Second, "yc", nil, "iam", "create-token", "--profile", s.Profile, "--folder-id", s.Folder,
		"--format", "text", "--no-pager", "--no-browser", "--no-cli-auto-prompt", "--retry", "0")
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(out))
	if len(token) > 16<<10 || !ycBearer.MatchString(token) {
		return "", errors.New("cannot obtain an IAM token; check the selected yc profile")
	}
	return token, nil
}

func (d *YCDriver) ImageID() string { return d.imageID }

// Evidence binds the local answers to the resolved cloud, image and SSH key.
// The token may rotate freely between preview, apply and recovery.
func (d *YCDriver) Evidence() string {
	data, _ := json.Marshal(struct {
		Spec                        ClusterSpec
		CloudID, ImageID, PublicKey string
	}{d.spec, d.cloudID, d.imageID, d.publicKey})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type ycStatus int

func (s ycStatus) Error() string { return fmt.Sprintf("Yandex Cloud returned HTTP %d", int(s)) }

func (d *YCDriver) get(ctx context.Context, endpoint string, out any) error {
	return d.request(ctx, http.MethodGet, endpoint, "", nil, out)
}

func (d *YCDriver) request(ctx context.Context, method, endpoint, uuid string, body any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if method != http.MethodGet && !ycUUID.MatchString(uuid) {
		return errors.New("invalid Yandex Cloud idempotency key")
	}
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil || len(data) > limit {
			return errors.New("invalid Yandex Cloud request body")
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, input)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil || !strings.HasSuffix(req.URL.Host, ".api.cloud.yandex.net") {
		return errors.New("invalid Yandex Cloud endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if uuid != "" {
		req.Header.Set("Idempotency-Key", uuid)
	}
	resp, err := d.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach Yandex Cloud")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ycStatus(resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > limit || !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) || json.Unmarshal(data, out) != nil {
		return errors.New("invalid or oversized Yandex Cloud response")
	}
	return nil
}

type ycOperation struct {
	ID       string
	Done     bool
	Error    *struct{ Code int }
	Response *struct {
		ID              string
		EffectiveDeltas []ycDelta
	}
}

// submit never retries a write. Polls use only the returned operation ID;
// a missing operation is not evidence that a resource has been deleted.
func (d *YCDriver) submit(ctx context.Context, method, endpoint, uuid string, body any, create bool) (ycOperation, error) {
	var op ycOperation
	if err := d.request(ctx, method, endpoint, uuid, body, &op); err != nil {
		switch err {
		case ycStatus(400), ycStatus(401), ycStatus(403), ycStatus(422):
			if create {
				return op, fmt.Errorf("%w: %v", ErrYCRejected, err)
			}
		case ycStatus(404):
			if method == http.MethodDelete {
				return op, nil
			}
		}
		return op, err
	}
	if !ycResourceID.MatchString(op.ID) {
		return op, errors.New("missing or invalid Yandex Cloud operation ID")
	}
	id := op.ID
	for !op.Done {
		select {
		case <-ctx.Done():
			return op, ctx.Err()
		case <-time.After(3 * time.Second):
		}
		op = ycOperation{}
		if err := d.get(ctx, ycOperations+id, &op); err != nil {
			return op, fmt.Errorf("wait for Yandex Cloud operation: %w", err)
		}
		if op.ID != id {
			return op, errors.New("Yandex Cloud operation ID changed")
		}
	}
	if op.Error != nil {
		return op, fmt.Errorf("Yandex Cloud operation failed (code %d)", op.Error.Code)
	}
	if op.Response == nil {
		return op, errors.New("Yandex Cloud did not confirm operation success")
	}
	return op, nil
}
