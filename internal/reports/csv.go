package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
)

// GenerateCSV serializes the student attendance and grading leaderboard to CSV.
func GenerateCSV(report *SessionReport) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	header := []string{
		"Rank",
		"Student_Nickname",
		"Client_ID",
		"Questions_Answered",
		"Correct_Answers",
		"Accuracy_Percent",
		"Total_Score",
		"Avg_Response_Time_Ms",
	}
	if err := writer.Write(header); err != nil {
		return nil, fmt.Errorf("failed to write CSV header: %w", err)
	}

	for _, row := range report.Leaderboard {
		record := []string{
			strconv.Itoa(row.Rank),
			row.StudentNickname,
			row.ClientID,
			strconv.Itoa(row.QuestionsAnswered),
			strconv.Itoa(row.CorrectAnswers),
			fmt.Sprintf("%.1f", row.AccuracyPercent),
			strconv.Itoa(row.TotalScore),
			strconv.Itoa(row.AvgResponseTimeMS),
		}
		if err := writer.Write(record); err != nil {
			return nil, fmt.Errorf("failed to write CSV row: %w", err)
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("failed to flush CSV writer: %w", err)
	}

	return buf.Bytes(), nil
}
