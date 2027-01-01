package updater

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNotFound reports that Docker has no container or image of that name.
var ErrNotFound = errors.New("not found")

// Engine is a minimal Docker Engine API client over a Unix socket, on unversioned paths.
type Engine struct {
	HTTP *http.Client
}

// socketTransport is a Transport speaking HTTP over the Unix socket at socket.
func socketTransport(socket string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		IdleConnTimeout: 30 * time.Second,
	}
}

// NewEngine returns an Engine speaking to the Docker socket at socket. The host in its URLs is "docker".
func NewEngine(socket string) *Engine {
	return &Engine{HTTP: &http.Client{Transport: socketTransport(socket)}}
}

func (e *Engine) httpClient() *http.Client {
	if e != nil && e.HTTP != nil {
		return e.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// Container is a Docker container, with the fields the updater reads.
type Container struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Image  string `json:"Image"`
	Config struct {
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
}

// Image is a Docker image, with the fields the updater reads.
type Image struct {
	ID     string `json:"Id"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
}

// InspectContainer returns the container named name.
func (e *Engine) InspectContainer(ctx context.Context, name string) (Container, error) {
	var c Container
	if err := e.do(ctx, http.MethodGet, "/containers/"+name+"/json", nil, &c); err != nil {
		return Container{}, err
	}
	return c, nil
}

// InspectImage returns the image ref, an image ID or a reference.
func (e *Engine) InspectImage(ctx context.Context, ref string) (Image, error) {
	var im Image
	if err := e.do(ctx, http.MethodGet, "/images/"+ref+"/json", nil, &im); err != nil {
		return Image{}, err
	}
	return im, nil
}

// FullContainer is a Docker container with the full fields the swap reads.
type FullContainer struct {
	ID              string         `json:"Id"`
	Name            string         `json:"Name"`
	Image           string         `json:"Image"`
	Config          map[string]any `json:"Config"`
	HostConfig      map[string]any `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]map[string]any `json:"Networks"`
	} `json:"NetworkSettings"`
	State struct {
		Running  bool `json:"Running"`
		ExitCode int  `json:"ExitCode"`
		Health   *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
}

// InspectFull returns the container named name with its full configuration and state.
func (e *Engine) InspectFull(ctx context.Context, name string) (FullContainer, error) {
	var c FullContainer
	if err := e.do(ctx, http.MethodGet, "/containers/"+name+"/json", nil, &c); err != nil {
		return FullContainer{}, err
	}
	return c, nil
}

// ImageConfig returns the Config object of the image ref, an image ID or a reference.
func (e *Engine) ImageConfig(ctx context.Context, ref string) (map[string]any, error) {
	var im struct {
		Config map[string]any `json:"Config"`
	}
	if err := e.do(ctx, http.MethodGet, "/images/"+ref+"/json", nil, &im); err != nil {
		return nil, err
	}
	return im.Config, nil
}

// Pull pulls image:tag, streaming the answer's JSON objects: one with an error is the pull's error. When user is
// not empty, the registry credentials go in the X-Registry-Auth header.
func (e *Engine) Pull(ctx context.Context, image, tag, user, password string) error {
	q := url.Values{}
	q.Set("fromImage", image)
	q.Set("tag", tag)
	headers := map[string]string{}
	if user != "" {
		host := image
		if h, _, found := strings.Cut(image, "/"); found {
			host = h
		}
		auth, err := json.Marshal(map[string]string{
			"username":      user,
			"password":      password,
			"serveraddress": host,
		})
		if err != nil {
			return err
		}
		headers["X-Registry-Auth"] = base64.URLEncoding.EncodeToString(auth)
	}
	return e.doWith(ctx, http.MethodPost, "/images/create?"+q.Encode(), nil, headers, false, false, func(resp *http.Response) error {
		dec := json.NewDecoder(resp.Body)
		for {
			var msg struct {
				Error       string `json:"error"`
				ErrorDetail struct {
					Message string `json:"message"`
				} `json:"errorDetail"`
			}
			if err := dec.Decode(&msg); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			if msg.Error != "" {
				return errors.New(msg.Error)
			}
			if msg.ErrorDetail.Message != "" {
				return errors.New(msg.ErrorDetail.Message)
			}
		}
	})
}

// Create creates a container named name with body, and returns its ID.
func (e *Engine) Create(ctx context.Context, name string, body any) (string, error) {
	var answer struct {
		ID string `json:"Id"`
	}
	if err := e.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body, &answer); err != nil {
		return "", err
	}
	return answer.ID, nil
}

// Start starts the container id. A 304 (already started) is a success.
func (e *Engine) Start(ctx context.Context, id string) error {
	return e.doWith(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil, true, false, func(resp *http.Response) error {
		return nil
	})
}

// Stop stops the container id, waiting up to seconds. A 304 (already stopped) is a success.
func (e *Engine) Stop(ctx context.Context, id string, seconds int) error {
	return e.doWith(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/stop?t=%d", id, seconds), nil, nil, true, false, func(resp *http.Response) error {
		return nil
	})
}

// Rename renames the container id to name.
func (e *Engine) Rename(ctx context.Context, id, name string) error {
	return e.do(ctx, http.MethodPost, "/containers/"+id+"/rename?name="+url.QueryEscape(name), nil, nil)
}

// Remove removes the container id, forced. A missing container is a success.
func (e *Engine) Remove(ctx context.Context, id string) error {
	return e.doWith(ctx, http.MethodDelete, "/containers/"+id+"?force=1", nil, nil, false, true, func(resp *http.Response) error {
		return nil
	})
}

// Wait waits for the container id to stop, and returns its exit code.
func (e *Engine) Wait(ctx context.Context, id string) (int, error) {
	var out struct {
		StatusCode int `json:"StatusCode"`
	}
	if err := e.do(ctx, http.MethodPost, "/containers/"+id+"/wait", nil, &out); err != nil {
		return 0, err
	}
	return out.StatusCode, nil
}

// Logs returns the last 200 lines of the container id's stdout and stderr. When the container has no TTY, Docker's
// framed output is demultiplexed into the plain text.
func (e *Engine) Logs(ctx context.Context, id string, tty bool) (string, error) {
	var raw []byte
	path := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=200", id)
	if err := e.doWith(ctx, http.MethodGet, path, nil, nil, false, false, func(resp *http.Response) error {
		b, err := io.ReadAll(resp.Body)
		raw = b
		return err
	}); err != nil {
		return "", err
	}
	if tty {
		return string(raw), nil
	}
	var out []byte
	for len(raw) >= 8 {
		size := int(binary.BigEndian.Uint32(raw[4:8]))
		raw = raw[8:]
		if size > len(raw) {
			break
		}
		out = append(out, raw[:size]...)
		raw = raw[size:]
	}
	return string(out), nil
}

// do sends method to path on the Engine socket, with body as JSON when it is not nil, and reads the JSON answer
// into out when out is not nil. A 404 is ErrNotFound; another non-2xx answer is an error carrying Docker's
// message when it gives one.
func (e *Engine) do(ctx context.Context, method, path string, body any, out any) error {
	return e.doWith(ctx, method, path, body, nil, false, false, func(resp *http.Response) error {
		if out != nil {
			return json.NewDecoder(resp.Body).Decode(out)
		}
		return nil
	})
}

// doWith is do for answers that are a stream rather than one JSON value: handle reads the successful answer's
// body. A 304 is a success when allowNotModified, and a 404 when allowNotFound.
func (e *Engine) doWith(ctx context.Context, method, path string, body any, headers map[string]string, allowNotModified, allowNotFound bool, handle func(resp *http.Response) error) error {
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		if allowNotFound {
			return nil
		}
		return ErrNotFound
	}
	if resp.StatusCode == http.StatusNotModified && allowNotModified {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&failure)
		if failure.Message != "" {
			return errors.New(failure.Message)
		}
		return fmt.Errorf("docker answered %d", resp.StatusCode)
	}
	return handle(resp)
}
