package cred

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

const serviceName = "taskdogctl"

func TokenFromEnv() string {
	return strings.TrimSpace(os.Getenv("TASKDOG_TOKEN"))
}

func keyForServer(server string) (string, error) {
	u, err := url.Parse(server)
	if err != nil {
		return "", err
	}
	if u.Host == "" {
		return "", fmt.Errorf("invalid server URL: %s", server)
	}
	return "token::" + u.Host, nil
}

func Get(server string) (string, error) {
	key, err := keyForServer(server)
	if err != nil {
		return "", err
	}
	return keyring.Get(serviceName, key)
}

func Set(server, token string) error {
	key, err := keyForServer(server)
	if err != nil {
		return err
	}
	return keyring.Set(serviceName, key, token)
}

func Delete(server string) error {
	key, err := keyForServer(server)
	if err != nil {
		return err
	}
	return keyring.Delete(serviceName, key)
}
