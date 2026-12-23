package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testParticipantLifecycle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, handler http.Handler, create func(string, string) *httptest.ResponseRecorder, owner string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `insert into rooms(id,name,capacity) values ('qa-participants-room','Participants',2)`); err != nil {
		t.Fatal("participant room fixture failed")
	}
	at := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
	body := fmt.Sprintf(`{"allocations":[{"room_id":"qa-participants-room","start":%q,"end":%q}]}`, at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339))
	w := create("participant-lifecycle", body)
	var created struct {
		Data struct {
			Occurrences []bookingOccurrence `json:"occurrences"`
		} `json:"data"`
	}
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &created) != nil || len(created.Data.Occurrences) != 1 {
		t.Fatalf("booking fixture status=%d body=%s", w.Code, w.Body.String())
	}
	o := created.Data.Occurrences[0]
	path := "/api/v1/bookings/" + o.ID + "/participants"
	call := func(method, url, payload, token string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, url, bytes.NewBufferString(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, r)
		if result.Code != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, url, result.Code, want, result.Body.String())
		}
	}
	call("POST", path, `{"user_id":"qa-other"}`, "token-other", 403)
	call("POST", path, `{"user_id":"qa-other"}`, owner, 201)
	call("POST", path, `{"user_id":"qa-other"}`, owner, 409)
	call("PUT", path+"/me/response", `{"response":"accepted"}`, "token-other", 200)
	call("POST", path+"/qa-admin/check-in", `{}`, "token-other", 403)
	call("POST", path+"/qa-other/check-in", `{}`, "token-other", 200)
	call("DELETE", path+"/qa-other", "", owner, 200)
	call("PUT", path+"/me/response", `{"response":"declined"}`, "token-other", 404)
	call("POST", path, `{"user_id":"qa-admin"}`, owner, 201)
	// Cancellation fanout excludes the removed participant and deduplicates an invited admin.
	call("POST", "/api/v1/bookings/"+o.ID+"/cancel", `{"all":true}`, owner, 200)
	rows, err := pool.Query(ctx, `select recipient_id,count(*) from notifications where booking_id=$1 and type='cancel' group by recipient_id`, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			t.Fatal(err)
		}
		got[id] = count
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(got) != 2 || got["qa-user"] != 1 || got["qa-admin"] != 1 {
		t.Errorf("cancellation fanout=%v", got)
	}
	call("POST", path, `{"user_id":"qa-other"}`, owner, 201)
	var response string
	var checked bool
	var active, removed, invites, removals int
	err = pool.QueryRow(ctx, `select (select response from booking_participants where booking_id=$1 and user_id='qa-other' and deleted_at is null), (select checked_in_at is not null from booking_participants where booking_id=$1 and user_id='qa-other' and deleted_at is null), (select count(*) from booking_participants where booking_id=$1 and user_id='qa-other' and deleted_at is null), (select count(*) from booking_participants where booking_id=$1 and user_id='qa-other' and deleted_at is not null), (select count(*) from notifications where booking_id=$1 and recipient_id='qa-other' and type='invitation'), (select count(*) from notifications where booking_id=$1 and recipient_id='qa-other' and type='invitation_removed')`, o.ID).Scan(&response, &checked, &active, &removed, &invites, &removals)
	if err != nil {
		t.Fatal(err)
	}
	if response != "pending" || checked || active != 1 || removed != 1 || invites != 2 || removals != 1 {
		t.Errorf("reinvitation state response=%s checked=%v active=%d removed=%d invitations=%d removals=%d", response, checked, active, removed, invites, removals)
	}
}
