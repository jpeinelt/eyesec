package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"time"

	"github.com/jpeinelt/eyesec/internal/model"
)

// RecordError describes an individual record that failed validation.
// RecordNumber is the one-based record index, excluding the CSV header.
type RecordError struct {
	RecordNumber int
	Err          error
}

// ParseResult contains successfully parsed activity logs and individual
// record failures, allowing valid records to be processed independently
// of invalid ones.
type ParseResult struct {
	Records  []model.ActivityLog
	Rejected []RecordError
}

// parseCSV parses semicolon-separated activity logs, skipping the header.
// Individual record validation failures are collected in ParseResult,
// while CSV reading and structural parsing errors abort processing.
func parseCSV(reader io.Reader) (ParseResult, error) {
	csvReader := csv.NewReader(reader)
	csvReader.Comma = ';'
	// Allow variable field counts because the category field is optional.
	csvReader.FieldsPerRecord = -1

	records, err := csvReader.ReadAll()
	if err != nil {
		return ParseResult{}, err
	}

	if len(records) < 2 {
		return ParseResult{}, fmt.Errorf("no activity records in CSV")
	}

	activityLogs := make([]model.ActivityLog, 0, len(records)-1)
	var rejected []RecordError

	// convert our csv records to []ActivityLog, skip the header
	for l, v := range records[1:] {
		activity, err := parseRecord(v)

		if err != nil {
			rejected = append(rejected, RecordError{
				RecordNumber: l + 1, // we need to add 1, since we skip the header
				Err:          err,
			})
			continue
		}

		activityLogs = append(activityLogs, activity)
	}

	return ParseResult{
		Records:  activityLogs,
		Rejected: rejected,
	}, nil
}

// parseRecord validates and converts a CSV record into an ActivityLog.
// The category field is optional, and timestamps are interpreted as UTC.
func parseRecord(record []string) (model.ActivityLog, error) {
	if len(record) < 5 || len(record) > 6 {
		return model.ActivityLog{}, errors.New("record has wrong number of fields")

	}
	id, err := strconv.ParseInt(record[0], 10, 64)
	if err != nil {
		return model.ActivityLog{}, fmt.Errorf("parsing activity ID: %w", err)
	}

	ip, err := netip.ParseAddr(record[2])
	if err != nil {
		return model.ActivityLog{}, fmt.Errorf("parsing activity IP: %w", err)
	}

	createdAt, err := time.Parse("02/01/2006 15:04", record[3])
	if err != nil {
		return model.ActivityLog{}, fmt.Errorf("parsing activity created_utc: %w", err)
	}

	activity := model.ActivityLog{
		ID:        id,
		AssetName: record[1],
		IP:        ip,
		CreatedAt: createdAt,
		Source:    record[4]}

	if len(record) == 6 {
		activity.Category = record[5]
	}

	return activity, nil
}
