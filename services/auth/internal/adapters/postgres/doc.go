// Package postgres keeps auth's accounts in Postgres: users with their emails sealed (EmailCodec),
// the apps, invites, the codes sent by email and the linked Steam accounts.
//
// Boundaries: the service reaches it through the ports it declares; the migrations
// (services/auth/migrations) make the tables.
// Invariants: an email is stored as an HMAC to find it by and a sealed copy, never in the clear;
// every query takes its values as parameters.
// Errors: the storage's errors (internal/storage), with the Postgres error's fields attached.
// Concurrency: safe for concurrent use; the pool bounds the connections.
package postgres
