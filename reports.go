package main

import (
	"encoding/csv"
	"net/http"
	"strings"
	"time"
)

// filters returns from, to and department; dates default to the last 30 days in Nairobi.
func filters(w http.ResponseWriter, r *http.Request) ([]any, bool) {
	now := time.Now().In(time.FixedZone("EAT", 3*60*60))
	v := []string{now.AddDate(0, 0, -29).Format("2006-01-02"), now.Format("2006-01-02")}
	for i, key := range []string{"from", "to"} {
		if s := r.URL.Query().Get(key); s != "" {
			if _, err := time.Parse("2006-01-02", s); err != nil {
				fail(w, 422, "dates must be YYYY-MM-DD")
				return nil, false
			}
			v[i] = s
		}
	}
	return []any{v[0], v[1], r.URL.Query().Get("department")}, true
}

const inRange = `(a.created_at AT TIME ZONE 'Africa/Nairobi')::date BETWEEN $1::date AND $2::date
	AND ($3::text='' OR lower(a.department)=lower($3::text))`

func management(w http.ResponseWriter, r *http.Request) {
	args, ok := filters(w, r)
	if !ok {
		return
	}
	var out []byte
	err := db.QueryRowContext(r.Context(), `WITH adm AS (SELECT * FROM admissions a WHERE `+inRange+`),
	ref AS (SELECT s.*,adm.department,
		(SELECT min(changed_at) FROM sha_status_history h WHERE h.referral_id=s.id AND h.new_status='VISITED') visited,
		(SELECT min(changed_at) FROM sha_status_history h WHERE h.referral_id=s.id AND h.new_status='COMPLETED') done
		FROM sha_referrals s JOIN adm ON adm.id=s.admission_id)
	SELECT json_build_object(
	'totals', json_build_object(
		'Admissions',(SELECT count(*) FROM adm),
		'Chose SHA',(SELECT count(*) FROM adm WHERE preference='SHA'),
		'Chose cash or private',(SELECT count(*) FROM adm WHERE preference='CASH'),
		'Asked for help',(SELECT count(*) FROM adm WHERE preference='ASSISTANCE'),
		'Completed',(SELECT count(*) FROM ref WHERE status='COMPLETED'),
		'Outstanding',(SELECT count(*) FROM ref WHERE status NOT IN('COMPLETED','DECLINED')),
		'Resolved %',(SELECT round(100.0*count(*) FILTER(WHERE status='COMPLETED')/NULLIF(count(*),0),1) FROM ref WHERE status<>'DECLINED'),
		'Average hours to desk visit',(SELECT round((avg(extract(epoch FROM visited-created_at))/3600)::numeric,1) FROM ref),
		'Average hours to completion',(SELECT round((avg(extract(epoch FROM done-created_at))/3600)::numeric,1) FROM ref),
		'Open discharge flags',(SELECT count(*) FROM desk_alerts d JOIN ref ON ref.admission_id=d.admission_id
			WHERE d.kind='DISCHARGE' AND d.resolved_at IS NULL AND ref.status NOT IN('COMPLETED','DECLINED')),
		'Admissions that changed payment',(SELECT count(DISTINCT c.admission_id) FROM preference_changes c JOIN adm ON adm.id=c.admission_id)),
	'By status',(SELECT COALESCE(json_object_agg(status,n),'{}') FROM (SELECT status,count(*) n FROM ref GROUP BY 1) x),
	'By department',(SELECT COALESCE(json_object_agg(department,n),'{}') FROM (SELECT department,count(*) n FROM ref GROUP BY 1) x),
	'Referrals by day',(SELECT COALESCE(json_object_agg(d,n ORDER BY d),'{}') FROM
		(SELECT (created_at AT TIME ZONE 'Africa/Nairobi')::date d,count(*) n FROM ref GROUP BY 1) x))`, args...).Scan(&out)
	if err != nil {
		oops(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(out)
}

// safe stops spreadsheet programs from running typed text as a formula.
func safe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func unresolvedCSV(w http.ResponseWriter, r *http.Request) {
	args, ok := filters(w, r)
	if !ok {
		return
	}
	rows, err := db.QueryContext(r.Context(), `SELECT s.reference,a.admission_number,a.department,s.status,
		to_char(a.created_at AT TIME ZONE 'Africa/Nairobi','YYYY-MM-DD HH24:MI')
		FROM sha_referrals s JOIN admissions a ON a.id=s.admission_id
		WHERE s.status NOT IN('COMPLETED','DECLINED') AND `+inRange+` ORDER BY a.created_at`, args...)
	if err != nil {
		oops(w, err)
		return
	}
	defer rows.Close()
	records := [][]string{{"Reference", "Admission", "Department", "Status", "Registered"}}
	for rows.Next() {
		var ref, adm, dept, st, at string
		if err := rows.Scan(&ref, &adm, &dept, &st, &at); err != nil {
			oops(w, err)
			return
		}
		records = append(records, []string{ref, safe(adm), safe(dept), st, at})
	}
	if err := rows.Err(); err != nil {
		oops(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Cache-Control", "no-store")
	csv.NewWriter(w).WriteAll(records)
}
