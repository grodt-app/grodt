package updater

import "reflect"

// recreateBody returns the create body for a new container from old, running image instead of the old image. It is
// everything of old.Config, less what only came from the old image (imageConfig): the old container's values that
// the new image's defaults should replace. old.Config is never mutated.
func recreateBody(old FullContainer, imageConfig map[string]any, image string) map[string]any {
	body := make(map[string]any, len(old.Config)+3)
	for k, v := range old.Config {
		body[k] = v
	}
	body["Image"] = image

	short := old.ID
	if len(short) > 12 {
		short = short[:12]
	}
	if host, ok := body["Hostname"].(string); ok && short != "" && host == short {
		delete(body, "Hostname")
	}

	if env, ok := body["Env"]; ok {
		imageEnv := map[string]bool{}
		if list, ok := stringList(imageConfig["Env"]); ok {
			for _, e := range list {
				imageEnv[e] = true
			}
		}
		if filtered, ok := filterStringSlice(env, func(s string) bool { return imageEnv[s] }); ok {
			body["Env"] = filtered
		}
	}

	if labels, ok := body["Labels"]; ok {
		if filtered, ok := filterLabels(labels, imageConfig["Labels"]); ok {
			body["Labels"] = filtered
		}
	}

	for _, key := range []string{"Cmd", "Entrypoint", "WorkingDir", "User", "Healthcheck", "StopSignal"} {
		v, ok := body[key]
		if !ok {
			continue
		}
		if imageValue, ok := imageConfig[key]; ok && reflect.DeepEqual(v, imageValue) {
			delete(body, key)
		}
	}

	body["HostConfig"] = old.HostConfig

	endpoints := make(map[string]any, len(old.NetworkSettings.Networks))
	for network, cfg := range old.NetworkSettings.Networks {
		endpoint := make(map[string]any, 3)
		if aliases, ok := cfg["Aliases"]; ok && aliases != nil {
			if filtered, ok := filterStringSlice(aliases, func(s string) bool { return short != "" && s == short }); ok {
				endpoint["Aliases"] = filtered
			} else {
				endpoint["Aliases"] = aliases
			}
		}
		if v, ok := cfg["IPAMConfig"]; ok && v != nil {
			endpoint["IPAMConfig"] = v
		}
		if v, ok := cfg["Links"]; ok && v != nil {
			endpoint["Links"] = v
		}
		endpoints[network] = endpoint
	}
	body["NetworkingConfig"] = map[string]any{"EndpointsConfig": endpoints}

	return body
}

// stringList returns v as a list of strings, for a JSON list or a Go one.
func stringList(v any) ([]string, bool) {
	switch t := v.(type) {
	case []string:
		return t, true
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// filterStringSlice returns v's list without the entries drop names, keeping v's type.
func filterStringSlice(v any, drop func(string) bool) (any, bool) {
	switch t := v.(type) {
	case []string:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if !drop(e) {
				out = append(out, e)
			}
		}
		return out, true
	case []any:
		out := make([]any, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			if !drop(s) {
				out = append(out, e)
			}
		}
		return out, true
	}
	return nil, false
}

// stringMap returns v as a map from keys to values, for a JSON object or a Go one.
func stringMap(v any) (map[string]any, bool) {
	switch t := v.(type) {
	case map[string]any:
		return t, true
	case map[string]string:
		out := make(map[string]any, len(t))
		for k, value := range t {
			out[k] = value
		}
		return out, true
	}
	return nil, false
}

// filterLabels returns old's labels without the keys whose value equals the image's.
func filterLabels(old any, image any) (any, bool) {
	imageLabels, _ := stringMap(image)
	switch t := old.(type) {
	case map[string]string:
		out := make(map[string]string, len(t))
		for k, v := range t {
			if imageValue, ok := imageLabels[k]; !ok || !reflect.DeepEqual(v, imageValue) {
				out[k] = v
			}
		}
		return out, true
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, v := range t {
			if imageValue, ok := imageLabels[k]; !ok || !reflect.DeepEqual(v, imageValue) {
				out[k] = v
			}
		}
		return out, true
	}
	return nil, false
}
