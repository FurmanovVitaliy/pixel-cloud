package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// In production auth refuses to run without TLS or with the repository's secrets; who may
// register is the operator's choice in every environment.
func TestProdIssues(t *testing.T) {
	t.Parallel()

	var c Config

	c.Registration.Open = true
	c.Registration.OAuthCreatesUsers = true
	c.App.Secret = "CHANGE_ME"
	c.Postgres.Password = "qwerty"
	c.Postgres.Username = "postgres"

	assert.Equal(t, []string{
		"grpc.tls_enabled is off",
		"tls.ca is not set: any process that reaches auth's port is served",
		"login_limit.failures is 0: a password is guessed with no limit per account",
		"admin_grpc.port is not set: the owner's panel cannot reach auth",
		"app.secret is a development value",
		"postgres.password is a development value",
		"postgres.username is the administrator: auth connects as a role of its own (auth-migrate makes it)",
		"redis.password is empty",
		"mail.resend_api_key is empty: no emails go out",
	}, []string(c.prodIssues()))

	c.GRPC.TLSEnabled = true
	c.TLS.CA = "/tls/services-ca.pem"
	c.AdminGRPC.Port, c.AdminGRPC.ClientCA = 44049, "/tls/ca.pem"
	c.LoginLimit.Failures, c.LoginLimit.Window = 10, 15*time.Minute
	c.App.Secret = "test-secret-0000000000000000000000000000000000"
	c.Postgres.Password, c.Redis.Password = "Zq4vP9xL2mN7bR1t", "Kd8sW3eY6uA0hJ5n"
	c.Postgres.Username = "auth"
	c.Mail.ResendAPIKey = "re_key"
	assert.Empty(t, c.prodIssues())
}
