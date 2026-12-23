//go:build integration

package service

import (
	"crypto/rand"
	"crypto/sha256"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

type accounts struct {
	password, bearer string
}

// Provision the two directories outside the application, as a deployment would.
// Every test run gets its own empty database and fresh credentials.
func provision(t *testing.T, provider string) accounts {
	t.Helper()
	db := database(t)
	ctx := t.Context()
	data := accounts{password: rand.Text(), bearer: rand.Text()}
	hash, err := bcrypt.GenerateFromPassword([]byte(data.password), bcrypt.DefaultCost)
	must(t, err)
	token := sha256.Sum256([]byte(data.bearer))
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO tenants(id,local_enabled,oidc_issuer) VALUES
			('west',true,NULL),('east',false,$1)`, provider)
	must(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO principals(id, display_name, issuer, subject) VALUES
			('local-alex','alex',NULL,NULL),('supervisor','admin',NULL,NULL),
			('new-user','new',NULL,NULL),('enterprise-alex','alex',$1,'subject-1')`, provider)
	must(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO directory(tenant_id,principal_id,username,password_hash) VALUES
			('west','local-alex','alex',$1),('west','supervisor','admin',$1),
			('west','new-user',NULL,NULL),('east','enterprise-alex',NULL,NULL)`, string(hash))
	must(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO memberships(tenant_id,id,principal_id,active) VALUES
			('west','w1','local-alex',true),('west','w2','supervisor',true),
			('east','e1','enterprise-alex',true);
		INSERT INTO member_roles VALUES ('west','w1','support'),('west','w2','admin'),('east','e1','engineer');
		INSERT INTO teams VALUES ('west','desk','客服一組'),('west','other','其他團隊'),('east','desk','工程一組');
		INSERT INTO member_teams VALUES ('west','w1','desk'),('east','e1','desk');
		INSERT INTO systems VALUES ('west','portal','申請系統'),('west','private','未授權系統'),('east','portal','查詢系統');
		INSERT INTO team_systems VALUES ('west','desk','portal'),('west','other','private'),('east','desk','portal');`)
	must(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO access_tokens(digest,tenant_id,member_id,version,scopes,expires_at)
		VALUES ($1,'west','w1',1,ARRAY['cases:read','members:manage'],now()+interval '1 hour')`, token[:])
	must(t, err)
	must(t, tx.Commit(ctx))
	return data
}
