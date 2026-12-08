package handlers

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
)

var mandatePhoneRe = regexp.MustCompile(`^\+?[0-9]{9,15}$`)

// parseMandateDate accepts the DD-MM-YYYY / DD/MM/YYYY formats sent by the UI and ISO dates.
func parseMandateDate(s string) (time.Time, error) {
	for _, layout := range []string{"02-01-2006", "02/01/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid date")
}

// validateCreateMandate enforces server-side rules independent of the frontend form.
func validateCreateMandate(req *CreateMandateRequest) error {
	if req.CustomerID <= 0 {
		return errors.New("customerId is required")
	}
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	if !mandatePhoneRe.MatchString(strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(req.PhoneNumber)) {
		return errors.New("invalid phoneNumber")
	}
	req.DebitAccount = strings.TrimSpace(req.DebitAccount)
	if !accountNumberRe.MatchString(req.DebitAccount) {
		return errors.New("invalid debitAccount")
	}
	for _, v := range []float64{req.TotalAmount, req.InstallmentAmount} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1e12 {
			return errors.New("amounts must be positive numbers")
		}
	}
	if req.InstallmentAmount > req.TotalAmount {
		return errors.New("installmentAmount cannot exceed totalAmount")
	}
	if req.Frequency < 1 || req.Frequency > 366 {
		return errors.New("invalid frequency")
	}
	switch strings.ToLower(strings.TrimSpace(req.FrequencyType)) {
	case "daily", "weekly", "monthly":
	default:
		return errors.New("invalid frequencyType")
	}
	start, err := parseMandateDate(req.StartDate)
	if err != nil {
		return errors.New("invalid startDate")
	}
	end, err := parseMandateDate(req.EndDate)
	if err != nil {
		return errors.New("invalid endDate")
	}
	if end.Before(start) {
		return errors.New("endDate cannot be before startDate")
	}
	if len(req.BillDetails) > 255 || hasControlChars(req.BillDetails) {
		return errors.New("invalid billDetails")
	}
	return nil
}
