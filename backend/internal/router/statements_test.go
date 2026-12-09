package router

import (
	"balance-monitor/internal/database"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestStatementCostsAndCash(t *testing.T) {
	db, err := database.Init(filepath.Join(t.TempDir(), "billing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO providers(id,name,authorization,new_api_user,upstream_url,created_at) VALUES(1,'供应商','','','','2020-01-01');
 INSERT INTO balance_history(provider_id,quota,balance,checked_at) VALUES(1,0,100,'2025-02-28 15:59:00'),(1,0,240,'2025-03-01 15:59:00');
 INSERT INTO accounting_records(provider_id,amount,date) VALUES(1,160,'2025-03-01');`)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("STATEMENT_READ_TOKEN", "test")
	router := Setup(db)
	read := func() (string, float64, float64) {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/statements/suppliers?date=2025-03-01", nil)
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var v struct {
			Suppliers []struct {
				Source     string
				Cost, Paid float64
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Suppliers) != 1 {
			t.Fatalf("unexpected: %d %s", w.Code, w.Body.String())
		}
		s := v.Suppliers[0]
		return s.Source, s.Cost, s.Paid
	}
	if s, _, p := read(); s != "pending" || p != 160 {
		t.Fatal(s, p)
	}
	if _, err = db.Exec("INSERT INTO statement_adjustments VALUES(1,'2025-03-01',200,0.8)"); err != nil {
		t.Fatal(err)
	}
	if s, c, p := read(); s != "balance" || c != 48 || p != 160 {
		t.Fatal(s, c, p)
	}
	if _, err = db.Exec("INSERT INTO provider_daily_consumption_history(provider_id,date,quota_consumed) VALUES(1,'2025-03-01',0)"); err != nil {
		t.Fatal(err)
	}
	if s, c, _ := read(); s != "usage" || c != 0 {
		t.Fatal(s, c)
	}
}
