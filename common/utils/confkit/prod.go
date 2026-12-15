package confkit

import (
	"errors"
	"slices"
	"strings"
)

// ProdIssues collects what makes a configuration unsafe in production: a
// service with environment prod refuses to start on any of them instead of running open.
type ProdIssues []string

// Require records issue unless ok.
func (p *ProdIssues) Require(ok bool, issue string) {
	if !ok {
		*p = append(*p, issue)
	}
}

// devSecrets are the values the repository and its examples carry: anyone can read them.
var devSecrets = []string{"change_me", "qwerty", "secret", "test", "test-secret", "password", "postgres", "redis", "admin"}

// Secret records an issue if the value of name is empty, shorter than minLen or a known
// development value.
func (p *ProdIssues) Secret(name, value string, minLen int) {
	switch {
	case value == "":
		p.Require(false, name+" is empty")
	case slices.Contains(devSecrets, strings.ToLower(value)):
		p.Require(false, name+" is a development value")
	case len(value) < minLen:
		p.Require(false, name+" is shorter than the minimum")
	}
}

// Err joins the issues into one error, nil without any.
func (p ProdIssues) Err() error {
	if len(p) == 0 {
		return nil
	}

	return errors.New("unsafe configuration for environment prod: " + strings.Join(p, "; "))
}
