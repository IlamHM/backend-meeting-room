package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type notificationCapture struct {
	query string
	args  []any
	err   error
}

func (n *notificationCapture) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	n.query, n.args = query, args
	return pgconn.CommandTag{}, n.err
}

func TestNotifyAllocation(t *testing.T) {
	sentinel := errors.New("insert failed")
	for _, admins := range []bool{false, true} {
		tx := &notificationCapture{err: sentinel}
		err := notifyAllocation(context.Background(), tx, "cancel", "booking", "allocation", "owner", admins)
		if !errors.Is(err, sentinel) || !reflect.DeepEqual(tx.args, []any{"cancel", "booking", "allocation", "owner", admins}) {
			t.Fatalf("err=%v args=%v", err, tx.args)
		}
		for _, fragment := range []string{"UNION SELECT id FROM users", "UNION SELECT user_id FROM booking_participants", "deleted_at IS NULL", "allocation_id"} {
			if !strings.Contains(tx.query, fragment) {
				t.Errorf("missing %q", fragment)
			}
		}
		if strings.Contains(tx.query, "response") {
			t.Fatal("recipient query must not filter by response")
		}
	}
}

func TestEventEndpointsRequireAuthentication(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/bookings/b1/history"}, {"GET", "/api/v1/notifications"}, {"PATCH", "/api/v1/notifications/n1"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			New(noDB{}).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != 401 {
				t.Fatalf("status = %d", w.Code)
			}
		})
	}
}
