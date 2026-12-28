package main

import (
	"context"
	"database/sql"
	"slices"
	"time"
)

// extraFields are optional registration details.
type extraFields struct {
	MiddleName  string `json:"middle_name"`
	DateOfBirth string `json:"date_of_birth"`
	Gender      string `json:"gender"`
	AltPhone    string `json:"alt_phone"`
	KinName     string `json:"kin_name"`
	KinPhone    string `json:"kin_phone"`
	Ward        string `json:"ward"`
}

// problem returns a message for the clerk, or "" when the details are valid.
func (e extraFields) problem() string {
	if e.DateOfBirth != "" {
		d, err := time.Parse("2006-01-02", e.DateOfBirth)
		if err != nil || d.After(time.Now()) || d.Year() < 1900 {
			return "check the date of birth"
		}
	}
	if !slices.Contains([]string{"", "FEMALE", "MALE", "OTHER"}, e.Gender) {
		return "invalid gender"
	}
	for _, p := range []string{e.AltPhone, e.KinPhone} {
		if p != "" && !phoneRe.MatchString(p) {
			return "check the alternative and next of kin phone numbers"
		}
	}
	return ""
}

// save never blanks a detail already held for a returning patient.
func (e extraFields) save(ctx context.Context, tx *sql.Tx, patientID, admissionID int) error {
	_, err := tx.ExecContext(ctx, `UPDATE patients SET middle_name=COALESCE(NULLIF($1,''),middle_name),
		date_of_birth=COALESCE(NULLIF($2::text,'')::date,date_of_birth), gender=COALESCE(NULLIF($3,''),gender),
		alt_phone=COALESCE(NULLIF($4,''),alt_phone), kin_name=COALESCE(NULLIF($5,''),kin_name),
		kin_phone=COALESCE(NULLIF($6,''),kin_phone) WHERE id=$7`,
		e.MiddleName, e.DateOfBirth, e.Gender, e.AltPhone, e.KinName, e.KinPhone, patientID)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE admissions SET ward=$1 WHERE id=$2`, e.Ward, admissionID)
	}
	return err
}
