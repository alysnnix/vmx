package provider

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
)

var (
	regMu    sync.RWMutex
	registry = map[string]Provider{}
)

func init() {
	Register(&GitHub{})
	Register(&GitLab{})
	Register(&Gitea{})
	Register(&Bitbucket{})
}

// Register adds a provider implementation by lowercase name.
func Register(p Provider) {
	regMu.Lock()
	defer regMu.Unlock()
	registry[strings.ToLower(p.Name())] = p
}

// Get returns a registered provider by name.
func Get(name string) (Provider, error) {
	regMu.RLock()
	defer regMu.RUnlock()
	p, ok := registry[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, fmt.Errorf("unknown CI provider %q", name)
	}
	return p, nil
}

// DetectFromURL infers the CI provider name and host URL from a repository URL.
// Self-hosted Git hosts default to "gitea" unless overridden via --provider.
func DetectFromURL(repoURL string) (providerName, hostURL string) {
	s := strings.TrimSpace(repoURL)
	host := "github.com"
	scheme := "https"

	if strings.HasPrefix(s, "git@") {
		if idx := strings.Index(s, ":"); idx > 4 {
			host = s[4:idx]
		}
	} else if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Host != "" {
			host = u.Host
			scheme = u.Scheme
		}
	}

	low := strings.ToLower(host)
	switch {
	case low == "github.com" || strings.HasSuffix(low, ".github.com"):
		return "github", scheme + "://" + host
	case low == "gitlab.com" || strings.Contains(low, "gitlab"):
		return "gitlab", scheme + "://" + host
	case low == "bitbucket.org" || strings.Contains(low, "bitbucket"):
		return "bitbucket", scheme + "://" + host
	default:
		return "gitea", scheme + "://" + host
	}
}
