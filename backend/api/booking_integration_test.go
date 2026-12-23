package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"meetingroom/backend/migrations"
)

func integrationDatabasePort(value string) (uint16, error) {
	if value == "" {
		return 35215, nil
	}
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("QA_TEST_DB_PORT must be an integer between 1 and 65535")
	}
	return uint16(port), nil
}

func TestIntegrationDatabasePort(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  uint16
		valid bool
	}{
		{"", 35215, true}, {"5432", 5432, true}, {"65535", 65535, true},
		{"0", 0, false}, {"65536", 0, false}, {"abc", 0, false}, {"-1", 0, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := integrationDatabasePort(tc.input)
			if got != tc.want || (err == nil) != tc.valid {
				t.Errorf("port %q: got %d, error %v", tc.input, got, err)
			}
		})
	}
}

// This test deliberately requires a dedicated, initially empty database.
func TestBookingPostgresIntegration(t *testing.T) {
	password := os.Getenv("QA_TEST_DB_PASSWORD")
	if password == "" {
		t.Skip("QA_TEST_DB_PASSWORD not set")
	}
	port, err := integrationDatabasePort(os.Getenv("QA_TEST_DB_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig("host=127.0.0.1 port=35215 dbname=meetingroom_test user=meetingroom_test password=placeholder sslmode=disable")
	if err != nil {
		t.Fatal("database configuration invalid")
	}
	// Do not inherit a connection string or credentials from a local file.
	cfg.ConnConfig.Host = "127.0.0.1"
	cfg.ConnConfig.Port = port
	cfg.ConnConfig.Database = "meetingroom_test"
	cfg.ConnConfig.User = "meetingroom_test"
	cfg.ConnConfig.Password = password
	cfg.ConnConfig.TLSConfig = nil
	cfg.ConnConfig.Fallbacks = nil
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("database pool creation failed")
	}
	defer pool.Close()
	var db, user string
	if err = pool.QueryRow(ctx, `select current_database(), current_user`).Scan(&db, &user); err != nil {
		t.Fatal("database connection failed")
	}
	if db != "meetingroom_test" || user != "meetingroom_test" {
		t.Fatal("unexpected database identity")
	}
	var tables int
	if err = pool.QueryRow(ctx, `select count(*) from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and c.relkind in ('r','p','v','m','S')`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("database is not demonstrably empty (objects=%d)", tables)
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatalf("migration failed: %v", err)
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatalf("migration replay failed: %v", err)
	}
	var migrationsCount int
	if err = pool.QueryRow(ctx, `select count(*) from schema_migrations`).Scan(&migrationsCount); err != nil || migrationsCount != 5 {
		t.Fatalf("migration ledger count=%d err=%v", migrationsCount, err)
	}
	t.Log("empty database migration and rerun: 5 migrations")
	_, err = pool.Exec(ctx, `insert into users(id,username,name,password_hash,role) values ('qa-user','qa-user','QA User','unused','user'); insert into rooms(id,name,capacity) values ('qa-r1','QA 1',2),('qa-r2','QA 2',2)`)
	if err != nil {
		t.Fatalf("fixture setup: %v", err)
	}
	token := "integration-test-token"
	hash := sha256.Sum256([]byte(token))
	if _, err = pool.Exec(ctx, `insert into sessions(token_hash,user_id,expires_at) values ($1,'qa-user',now()+interval '1 hour')`, hash[:]); err != nil {
		t.Fatalf("session fixture: %v", err)
	}
	handler := New(pool)
	start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	payload := func(room string, at time.Time) string {
		return fmt.Sprintf(`{"allocations":[{"room_id":%q,"start":%q,"end":%q}]}`, room, at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339))
	}
	request := func(key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/bookings", bytes.NewBufferString(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	counts := func() [5]int {
		var c [5]int
		err := pool.QueryRow(ctx, `select (select count(*) from booking_series),(select count(*) from bookings),(select count(*) from booking_allocations),(select count(*) from booking_history),(select count(*) from notifications)`).Scan(&c[0], &c[1], &c[2], &c[3], &c[4])
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	base := request("base", payload("qa-r2", start))
	if base.Code != 201 {
		t.Fatalf("base booking status=%d body=%s", base.Code, base.Body.String())
	}
	before := counts()
	multi := fmt.Sprintf(`{"allocations":[{"room_id":"qa-r1","start":%q,"end":%q},{"room_id":"qa-r2","start":%q,"end":%q}]}`, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339))
	w := request("multi-conflict", multi)
	if w.Code != 409 || counts() != before {
		t.Fatalf("multi-room rollback status=%d counts before=%v after=%v", w.Code, before, counts())
	}
	t.Log("multi-room conflict: 409, all five persisted object counts unchanged")
	recStart := start.Add(-24 * time.Hour)
	rec := fmt.Sprintf(`{"allocations":[{"room_id":"qa-r2","start":%q,"end":%q}],"recurrence":{"frequency":"daily","count":2}}`, recStart.Format(time.RFC3339), recStart.Add(time.Hour).Format(time.RFC3339))
	w = request("rec-conflict", rec)
	if w.Code != 409 || counts() != before {
		t.Fatalf("recurring rollback status=%d counts before=%v after=%v", w.Code, before, counts())
	}
	t.Log("recurring later conflict: 409, all five persisted object counts unchanged")
	parallelBody := payload("qa-r1", start.Add(3*time.Hour))
	var results [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-gate
			results[i] = request(fmt.Sprintf("parallel-%d", i), parallelBody)
		}(i)
	}
	close(gate)
	wg.Wait()
	if !((results[0].Code == 201 && results[1].Code == 409) || (results[0].Code == 409 && results[1].Code == 201)) {
		t.Fatalf("parallel statuses %d, %d", results[0].Code, results[1].Code)
	}
	var n int
	if err = pool.QueryRow(ctx, `select count(*) from booking_allocations where room_id='qa-r1' and starts_at=$1 and status='booked'`, start.Add(3*time.Hour)).Scan(&n); err != nil || n != 1 {
		t.Fatalf("parallel persisted allocation count=%d err=%v", n, err)
	}
	t.Logf("parallel different keys: statuses %d/%d; one allocation", results[0].Code, results[1].Code)
	replayBody := payload("qa-r1", start.Add(6*time.Hour))
	first := request("replay", replayBody)
	afterFirst := counts()
	again := request("replay", replayBody)
	if first.Code != 201 || again.Code != 201 || !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) || counts() != afterFirst {
		t.Fatalf("replay status=%d/%d body equal=%v counts unchanged=%v", first.Code, again.Code, bytes.Equal(first.Body.Bytes(), again.Body.Bytes()), counts() == afterFirst)
	}
	var decoded map[string]any
	if json.Unmarshal([]byte(replayBody), &decoded) != nil {
		t.Fatal("invalid fixture JSON")
	}
	reordered, _ := json.Marshal(decoded)
	if r := request("replay", string(reordered)); r.Code != 201 || !bytes.Equal(first.Body.Bytes(), r.Body.Bytes()) {
		t.Fatalf("structural replay status=%d", r.Code)
	}
	if r := request("replay", payload("qa-r1", start.Add(8*time.Hour))); r.Code != 409 {
		t.Fatalf("changed payload status=%d", r.Code)
	}
	t.Log("idempotency: identical and structural replay 201 with identical body; changed payload 409; counts unchanged on identical replay")
	var created struct {
		Data struct {
			Occurrences []struct {
				ID          string `json:"id"`
				Allocations []struct {
					ID string `json:"id"`
				} `json:"allocations"`
			} `json:"occurrences"`
		} `json:"data"`
	}
	if err := json.Unmarshal(base.Body.Bytes(), &created); err != nil || len(created.Data.Occurrences) != 1 || len(created.Data.Occurrences[0].Allocations) != 1 {
		t.Fatal("invalid created booking response")
	}
	occ := created.Data.Occurrences[0]
	manage := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if auth {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	path := "/api/v1/bookings/" + occ.ID
	if w = manage("GET", path, "", true); w.Code != 200 {
		t.Fatalf("detail: %d %s", w.Code, w.Body.String())
	}
	if w = manage("GET", "/api/v1/bookings?limit=1", "", true); w.Code != 200 {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	if w = manage("POST", path+"/check-in", fmt.Sprintf(`{"allocation_id":%q}`, occ.Allocations[0].ID), true); w.Code != 409 {
		t.Fatalf("early check-in: %d %s", w.Code, w.Body.String())
	}
	cancelBody := fmt.Sprintf(`{"allocation_ids":[%q]}`, occ.Allocations[0].ID)
	if w = manage("POST", path+"/cancel", cancelBody, true); w.Code != 200 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
	afterCancel := counts()
	if w = manage("POST", path+"/cancel", cancelBody, true); w.Code != 200 || counts() != afterCancel {
		t.Fatalf("cancel retry: %d counts changed=%v", w.Code, counts() != afterCancel)
	}

	t.Run("booking actions", func(t *testing.T) {
		// Unique fixtures are confined to the dedicated, initially empty database.
		if _, err := pool.Exec(ctx, `insert into users(id,username,name,password_hash,role) values ('qa-other','qa-other','QA Other','unused','user'),('qa-admin','qa-admin','QA Admin','unused','admin')`); err != nil {
			t.Fatalf("identity fixture failed: %v", err)
		}
		for _, who := range []string{"other", "admin"} {
			h := sha256.Sum256([]byte("token-" + who))
			if _, err := pool.Exec(ctx, `insert into sessions(token_hash,user_id,expires_at) values ($1,$2,now()+interval '1 hour')`, h[:], "qa-"+who); err != nil {
				t.Fatal("session fixture failed")
			}
		}
		as := func(method, url, body, bearer string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, url, bytes.NewBufferString(body))
			r.Header.Set("Authorization", "Bearer "+bearer)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}
		at := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
		body := fmt.Sprintf(`{"allocations":[{"room_id":"qa-r1","start":%q,"end":%q},{"room_id":"qa-r2","start":%q,"end":%q}]}`, at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339), at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339))
		result := request("actions", body)
		var creation struct {
			Data struct {
				Occurrences []bookingOccurrence `json:"occurrences"`
			} `json:"data"`
		}
		if result.Code != 201 || json.Unmarshal(result.Body.Bytes(), &creation) != nil || len(creation.Data.Occurrences) != 1 || len(creation.Data.Occurrences[0].Allocations) != 2 {
			t.Fatalf("action fixture status=%d or invalid response", result.Code)
		}
		o := creation.Data.Occurrences[0]
		url := "/api/v1/bookings/" + o.ID
		for _, tc := range []struct{ method, url, body string }{
			{"GET", url, ""}, {"POST", url + "/cancel", `{"all":true}`}, {"POST", url + "/check-in", fmt.Sprintf(`{"allocation_id":%q}`, o.Allocations[0].ID)},
		} {
			if got := as(tc.method, tc.url, tc.body, "token-other"); got.Code != 403 {
				t.Errorf("other user %s %s: status=%d want 403", tc.method, tc.url, got.Code)
			}
		}
		if got := as("GET", url, "", "token-admin"); got.Code != 200 {
			t.Errorf("admin detail status=%d", got.Code)
		}
		for _, tc := range []struct {
			bearer string
			want   bool
		}{{token, true}, {"token-other", false}, {"token-admin", true}} {
			got := as("GET", "/api/v1/bookings?limit=100", "", tc.bearer)
			var list struct {
				Data []bookingOccurrence `json:"data"`
			}
			if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &list) != nil {
				t.Fatalf("list status=%d or invalid response", got.Code)
			}
			found := false
			for _, item := range list.Data {
				if item.ID == o.ID {
					found = true
					if item.OwnerID != o.OwnerID || len(item.Allocations) != 2 {
						t.Error("list occurrence incomplete")
					}
				}
			}
			if found != tc.want {
				t.Errorf("list contains fixture=%v want %v", found, tc.want)
			}
		}
		checkBody := fmt.Sprintf(`{"allocation_id":%q}`, o.Allocations[0].ID)
		firstCheck := as("POST", url+"/check-in", checkBody, token)
		afterCheck := counts()
		retryCheck := as("POST", url+"/check-in", checkBody, token)
		if firstCheck.Code != 200 || retryCheck.Code != 200 || !bytes.Equal(firstCheck.Body.Bytes(), retryCheck.Body.Bytes()) || counts() != afterCheck {
			t.Error("check-in retry must return same occurrence without duplicate events")
		}
		cancel := fmt.Sprintf(`{"allocation_ids":[%q]}`, o.Allocations[1].ID)
		partial := as("POST", url+"/cancel", cancel, token)
		var detail struct {
			Data bookingOccurrence `json:"data"`
		}
		if partial.Code != 200 || json.Unmarshal(partial.Body.Bytes(), &detail) != nil || len(detail.Data.Allocations) != 2 || detail.Data.Status != "booked" {
			t.Error("partial cancel must preserve checked-in allocation")
		}
		statuses := make(map[string]string, len(detail.Data.Allocations))
		for _, allocation := range detail.Data.Allocations {
			statuses[allocation.ID] = string(allocation.Status)
		}
		if statuses[o.Allocations[0].ID] != "checked_in" || statuses[o.Allocations[1].ID] != "cancelled" {
			t.Error("partial cancel must preserve checked-in allocation")
		}
		afterPartial := counts()
		if retry := as("POST", url+"/cancel", cancel, token); retry.Code != 200 || !bytes.Equal(partial.Body.Bytes(), retry.Body.Bytes()) || counts() != afterPartial {
			t.Error("partial cancel retry changed result or events")
		}
		// A no-show and a cancellable allocation in one request must roll back together.
		if _, err := pool.Exec(ctx, `update booking_allocations set status='no_show' where id=$1`, o.Allocations[1].ID); err != nil {
			t.Fatal("no-show fixture failed")
		}
		beforeRollback := counts()
		beforeDetail := as("GET", url, "", token)
		failed := as("POST", url+"/cancel", `{"all":true}`, token)
		afterDetail := as("GET", url, "", token)
		if failed.Code != 409 || beforeDetail.Code != 200 || afterDetail.Code != 200 || !bytes.Equal(beforeDetail.Body.Bytes(), afterDetail.Body.Bytes()) || counts() != beforeRollback {
			t.Error("mixed invalid cancel must roll back all states and events")
		}
	})
	t.Run("participant lifecycle", func(t *testing.T) {
		testParticipantLifecycle(t, ctx, pool, handler, request, token)
	})
}
