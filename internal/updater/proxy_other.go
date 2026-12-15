//go:build !windows

package updater

import (
	"net/http"
	"net/url"
)

func resolveOSProxy(*http.Request) (*url.URL, error) {
	return nil, nil
}
