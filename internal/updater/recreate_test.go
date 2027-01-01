package updater

import (
	"reflect"
	"testing"
)

func TestRecreateBody(t *testing.T) {
	const id = "0123456789abcdef0123"
	const short = "0123456789ab"
	for _, c := range []struct {
		name     string
		config   map[string]any
		networks map[string]map[string]any
		imageCfg map[string]any
		image    string
		want     map[string]any
	}{
		{
			name: "image defaults dropped, container's own kept",
			config: map[string]any{
				"Image":    "ghcr.io/grodt-app/grodt:0.17.0",
				"Hostname": short,
				"Env":      []any{"HOST=0.0.0.0", "PORT=8080", "ORIGINS=x"},
				"Labels":   map[string]any{"org.opencontainers.image.version": "v0.17.0", "traefik.enable": "true"},
				"Cmd":      []any{"serve"},
				"User":     "grodt",
			},
			networks: map[string]map[string]any{
				"proxy": {"Aliases": []any{short, "grodt"}, "IPAddress": "1.2.3.4"},
			},
			imageCfg: map[string]any{
				"Env":    []any{"HOST=0.0.0.0", "PORT=8080", "PATH=/bin"},
				"Labels": map[string]any{"org.opencontainers.image.version": "v0.17.0"},
				"Cmd":    []any{"serve"},
			},
			image: "ghcr.io/grodt-app/grodt:0.18.1",
			want: map[string]any{
				"Image":  "ghcr.io/grodt-app/grodt:0.18.1",
				"Env":    []any{"ORIGINS=x"},
				"Labels": map[string]any{"traefik.enable": "true"},
				"User":   "grodt",
				"HostConfig": map[string]any{
					"Binds":       []any{"grodt-data:/data"},
					"NetworkMode": "bridge",
				},
				"NetworkingConfig": map[string]any{
					"EndpointsConfig": map[string]any{
						"proxy": map[string]any{"Aliases": []any{"grodt"}},
					},
				},
			},
		},
		{
			name: "hostname and different cmd kept",
			config: map[string]any{
				"Image":    "ghcr.io/grodt-app/grodt:0.17.0",
				"Hostname": "grodt-host",
				"Cmd":      []any{"serve", "--x"},
			},
			imageCfg: map[string]any{"Cmd": []any{"serve"}},
			image:    "ghcr.io/grodt-app/grodt:0.18.1",
			want: map[string]any{
				"Image":    "ghcr.io/grodt-app/grodt:0.18.1",
				"Hostname": "grodt-host",
				"Cmd":      []any{"serve", "--x"},
				"HostConfig": map[string]any{
					"Binds": []any{"grodt-data:/data"},
				},
				"NetworkingConfig": map[string]any{
					"EndpointsConfig": map[string]any{},
				},
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			hostConfig := map[string]any{"Binds": []any{"grodt-data:/data"}}
			if c.name == "image defaults dropped, container's own kept" {
				hostConfig["NetworkMode"] = "bridge"
			}
			old := FullContainer{ID: id, Config: c.config, HostConfig: hostConfig, NetworkSettings: struct {
				Networks map[string]map[string]any `json:"Networks"`
			}{Networks: c.networks}}
			got := recreateBody(old, c.imageCfg, c.image)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("recreateBody =\n%#v\nwant\n%#v", got, c.want)
			}
			if !reflect.DeepEqual(got["HostConfig"], hostConfig) {
				t.Errorf("HostConfig = %#v; want it passed through unchanged %#v", got["HostConfig"], hostConfig)
			}
		})
	}
}

func TestRecreateBodyDoesNotMutateOldConfig(t *testing.T) {
	const id = "0123456789abcdef0123"
	const short = "0123456789ab"
	labels := map[string]any{"org.opencontainers.image.version": "v0.17.0", "traefik.enable": "true"}
	env := []any{"HOST=0.0.0.0", "ORIGINS=x"}
	config := map[string]any{
		"Image":    "ghcr.io/grodt-app/grodt:0.17.0",
		"Hostname": short,
		"Env":      env,
		"Labels":   labels,
		"Cmd":      []any{"serve"},
	}
	old := FullContainer{ID: id, Config: config}
	imageCfg := map[string]any{
		"Env":    []any{"HOST=0.0.0.0"},
		"Labels": map[string]any{"org.opencontainers.image.version": "v0.17.0"},
		"Cmd":    []any{"serve"},
	}
	_ = recreateBody(old, imageCfg, "ghcr.io/grodt-app/grodt:0.18.1")
	if config["Hostname"] != short || config["Image"] != "ghcr.io/grodt-app/grodt:0.17.0" {
		t.Errorf("old.Config mutated at the top level: %#v", config)
	}
	if len(labels) != 2 || labels["org.opencontainers.image.version"] != "v0.17.0" {
		t.Errorf("old labels mutated: %#v", labels)
	}
	if len(env) != 2 || env[0] != "HOST=0.0.0.0" {
		t.Errorf("old env mutated: %#v", env)
	}
	if _, ok := config["Cmd"]; !ok {
		t.Errorf("old Cmd removed: %#v", config)
	}
}
