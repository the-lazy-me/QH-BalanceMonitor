package router

import (
	"crypto/subtle"
	"database/sql"
	"github.com/gin-gonic/gin"
	"net/http"
	"os"
	"time"
)

// NetCredit includes credited top-ups and all other non-consumption movements in vendor units.
func statementAdjustment(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var v struct {
			ProviderID int      `json:"provider_id"`
			Date       string   `json:"date"`
			NetCredit  *float64 `json:"net_credit"`
			Price      float64  `json:"price"`
		}
		if c.ShouldBindJSON(&v) != nil || v.ProviderID < 1 || v.NetCredit == nil || v.Price <= 0 {
			c.JSON(400, gin.H{"error": "请填写供应商、到账及调整额度和采购单价"})
			return
		}
		if _, err := time.Parse(time.DateOnly, v.Date); err != nil {
			c.JSON(400, gin.H{"error": "日期无效"})
			return
		}
		_, err := db.Exec("INSERT INTO statement_adjustments(provider_id,date,net_credit,price) VALUES(?,?,?,?) ON CONFLICT(provider_id,date) DO UPDATE SET net_credit=excluded.net_credit,price=excluded.price", v.ProviderID, v.Date, *v.NetCredit, v.Price)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"success": true})
	}
}

func statementSuppliers(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := os.Getenv("STATEMENT_READ_TOKEN")
		if key == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+key)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		day := c.Query("date")
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			c.AbortWithStatus(400)
			return
		}
		rows, err := db.Query(`WITH day(d) AS (VALUES (?))
 SELECT p.id,p.name,h.quota_consumed,coalesce(a.price,(SELECT price FROM statement_prices WHERE provider_id=p.id AND effective<=d ORDER BY effective DESC LIMIT 1)),a.net_credit,
 (SELECT balance FROM balance_history WHERE provider_id=p.id AND date(checked_at,'+8 hours')=date(d,'-1 day') ORDER BY checked_at DESC,id DESC LIMIT 1),
 (SELECT balance FROM balance_history WHERE provider_id=p.id AND date(checked_at,'+8 hours')=d ORDER BY checked_at DESC,id DESC LIMIT 1),
 coalesce((SELECT sum(amount) FROM accounting_records WHERE provider_id=p.id AND date=d),0)
 FROM providers p CROSS JOIN day LEFT JOIN provider_daily_consumption_history h ON h.provider_id=p.id AND h.date=d
 LEFT JOIN statement_adjustments a ON a.provider_id=p.id AND a.date=d
 WHERE date(p.created_at,'+8 hours')<=d ORDER BY p.id`, day)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		defer rows.Close()
		result := []gin.H{}
		for rows.Next() {
			var id int
			var name string
			var usage, price, credit, opening, closing sql.NullFloat64
			var paid float64
			if err = rows.Scan(&id, &name, &usage, &price, &credit, &opening, &closing, &paid); err != nil {
				c.AbortWithStatus(500)
				return
			}
			item := gin.H{"id": id, "name": name, "paid": paid, "source": "pending"}
			if price.Valid && price.Float64 > 0 {
				switch {
				case usage.Valid && usage.Float64 >= 0:
					item["source"] = "usage"
					item["cost"] = usage.Float64 / 500000 * price.Float64
				case opening.Valid && closing.Valid && credit.Valid:
					units := opening.Float64 + credit.Float64 - closing.Float64
					if units >= 0 {
						item["source"] = "balance"
						item["cost"] = units * price.Float64
					}
				}
			}
			result = append(result, item)
		}
		if rows.Err() != nil {
			c.AbortWithStatus(500)
			return
		}
		c.JSON(200, gin.H{"date": day, "suppliers": result})
	}
}

// 仅向经营系统返回监控账号编号、余额、预警阈值和当前采购价。
func statementSupply(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := os.Getenv("STATEMENT_READ_TOKEN")
		if key == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+key)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		rows, err := db.Query(`SELECT p.id,p.alert_threshold,
    COALESCE((SELECT price FROM statement_adjustments WHERE provider_id=p.id AND date=date('now','+8 hours')),p.price_ratio),
    (SELECT balance FROM balance_history WHERE provider_id=p.id ORDER BY checked_at DESC,id DESC LIMIT 1)
    FROM providers p WHERE p.enabled=1 ORDER BY p.id`)
		if err != nil {
			c.AbortWithStatus(500)
			return
		}
		defer rows.Close()
		items := []gin.H{}
		for rows.Next() {
			var id int
			var threshold, price float64
			var balance *float64
			if rows.Scan(&id, &threshold, &price, &balance) != nil {
				c.AbortWithStatus(500)
				return
			}
			items = append(items, gin.H{"id": id, "price": price, "threshold": threshold, "balance": balance})
		}
		if rows.Err() != nil {
			c.AbortWithStatus(500)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(200, items)
	}
}
