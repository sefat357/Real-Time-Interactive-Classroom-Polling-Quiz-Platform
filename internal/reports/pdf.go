package reports

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/jung-kurt/gofpdf"
)

// GeneratePDF builds a formatted post-session PDF report containing the session summary,
// question-by-question accuracy breakdown, student leaderboard, and Q&A log.
func GeneratePDF(report *SessionReport) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddPage()

	// 1. Session Summary Header
	pdf.SetFillColor(30, 41, 59)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(0, 11, sanitizeLatin1("Classroom Live Quiz & Polling Report"), "", 1, "L", true, 0, "")

	pdf.SetFillColor(241, 245, 249)
	pdf.SetTextColor(15, 23, 42)
	pdf.SetFont("Arial", "B", 12)
	pdf.Ln(3)
	pdf.MultiCell(0, 7, sanitizeLatin1(fmt.Sprintf("Quiz: %s", report.QuizTitle)), "", "L", false)

	pdf.SetFont("Arial", "", 10)
	endedText := "Active / Not Recorded"
	if report.EndedAt != nil {
		endedText = report.EndedAt.UTC().Format("2006-01-02 15:04:05 UTC")
	}
	metaLine1 := fmt.Sprintf(
		"Session PIN: %s   |   Status: %s   |   Participants: %d   |   Overall Accuracy: %.1f%%",
		report.PIN, report.Status, report.TotalParticipants, report.OverallAccuracy,
	)
	metaLine2 := fmt.Sprintf(
		"Started: %s   |   Ended: %s   |   Questions: %d   |   Responses: %d",
		report.StartedAt.UTC().Format("2006-01-02 15:04:05 UTC"),
		endedText,
		report.TotalQuestions,
		report.TotalResponses,
	)
	pdf.CellFormat(0, 6, sanitizeLatin1(metaLine1), "", 1, "L", true, 0, "")
	pdf.CellFormat(0, 6, sanitizeLatin1(metaLine2), "", 1, "L", true, 0, "")
	pdf.Ln(5)

	// 2. Question-by-Question Accuracy Table
	drawSectionTitle(pdf, "Question-by-Question Accuracy Breakdown")
	if len(report.QuestionBreakdowns) == 0 {
		drawEmptyNotice(pdf, "No questions recorded for this quiz.")
	} else {
		qHeaders := []string{"#", "Question", "Type", "Resp", "Correct", "Acc %", "Avg ms"}
		qWidths := []float64{10, 84, 24, 16, 18, 16, 14}
		drawTableHeader(pdf, qHeaders, qWidths)

		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(15, 23, 42)
		for i, q := range report.QuestionBreakdowns {
			ensureSpace(pdf, 12, func() {
				drawTableHeader(pdf, qHeaders, qWidths)
				pdf.SetFont("Arial", "", 9)
				pdf.SetTextColor(15, 23, 42)
			})
			qText := truncateString(sanitizeLatin1(q.QuestionText), 52)
			qType := sanitizeLatin1(q.QuestionType)
			if qType == "MULTIPLE_CHOICE" {
				qType = "Quiz"
			} else if qType == "POLL" {
				qType = "Poll"
			}
			row := []string{
				fmt.Sprintf("%d", i+1),
				qText,
				qType,
				fmt.Sprintf("%d", q.TotalResponses),
				fmt.Sprintf("%d", q.CorrectCount),
				fmt.Sprintf("%.1f%%", q.AccuracyPercent),
				fmt.Sprintf("%d", q.AvgResponseTimeMS),
			}
			aligns := []string{"C", "L", "C", "R", "R", "R", "R"}
			drawTableRow(pdf, row, qWidths, aligns, i%2 == 1)
		}
	}
	pdf.Ln(6)

	// 3. Student Attendance & Grading Leaderboard
	drawSectionTitle(pdf, "Student Attendance & Grading Leaderboard")
	if len(report.Leaderboard) == 0 {
		drawEmptyNotice(pdf, "No student submissions recorded in this session.")
	} else {
		sHeaders := []string{"Rank", "Student Nickname", "Client ID", "Ans", "Corr", "Acc %", "Score", "Avg ms"}
		sWidths := []float64{12, 48, 36, 14, 14, 18, 22, 18}
		drawTableHeader(pdf, sHeaders, sWidths)

		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(15, 23, 42)
		for i, stu := range report.Leaderboard {
			ensureSpace(pdf, 12, func() {
				drawTableHeader(pdf, sHeaders, sWidths)
				pdf.SetFont("Arial", "", 9)
				pdf.SetTextColor(15, 23, 42)
			})
			row := []string{
				fmt.Sprintf("%d", stu.Rank),
				truncateString(sanitizeLatin1(stu.StudentNickname), 28),
				truncateString(sanitizeLatin1(stu.ClientID), 20),
				fmt.Sprintf("%d", stu.QuestionsAnswered),
				fmt.Sprintf("%d", stu.CorrectAnswers),
				fmt.Sprintf("%.1f%%", stu.AccuracyPercent),
				fmt.Sprintf("%d", stu.TotalScore),
				fmt.Sprintf("%d", stu.AvgResponseTimeMS),
			}
			aligns := []string{"C", "L", "L", "R", "R", "R", "R", "R"}
			drawTableRow(pdf, row, sWidths, aligns, i%2 == 1)
		}
	}
	pdf.Ln(6)

	// 4. Classroom Q&A Log
	drawSectionTitle(pdf, "Classroom Q&A Log")
	if len(report.QAItems) == 0 {
		drawEmptyNotice(pdf, "No student Q&A questions were posted during this session.")
	} else {
		qaHeaders := []string{"Votes", "Status", "Student", "Question"}
		qaWidths := []float64{16, 24, 38, 104}
		drawTableHeader(pdf, qaHeaders, qaWidths)

		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(15, 23, 42)
		for i, item := range report.QAItems {
			ensureSpace(pdf, 14, func() {
				drawTableHeader(pdf, qaHeaders, qaWidths)
				pdf.SetFont("Arial", "", 9)
				pdf.SetTextColor(15, 23, 42)
			})
			status := "Open"
			if item.IsAnswered {
				status = "Answered"
			}
			row := []string{
				fmt.Sprintf("%d", item.Upvotes),
				status,
				truncateString(sanitizeLatin1(item.StudentNickname), 22),
				truncateString(sanitizeLatin1(item.Content), 64),
			}
			aligns := []string{"C", "C", "L", "L"}
			drawTableRow(pdf, row, qaWidths, aligns, i%2 == 1)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("failed to generate PDF output: %w", err)
	}
	return buf.Bytes(), nil
}

func drawSectionTitle(pdf *gofpdf.Fpdf, title string) {
	ensureSpace(pdf, 20, nil)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(0, 8, sanitizeLatin1(title), "B", 1, "L", false, 0, "")
	pdf.Ln(2)
}

func drawEmptyNotice(pdf *gofpdf.Fpdf, text string) {
	pdf.SetFont("Arial", "I", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 7, sanitizeLatin1(text), "", 1, "L", false, 0, "")
}

func drawTableHeader(pdf *gofpdf.Fpdf, headers []string, widths []float64) {
	pdf.SetFillColor(51, 65, 85)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Arial", "B", 9)
	for i, h := range headers {
		pdf.CellFormat(widths[i], 7, sanitizeLatin1(h), "1", 0, "C", true, 0, "")
	}
	pdf.Ln(-1)
}

func drawTableRow(pdf *gofpdf.Fpdf, cols []string, widths []float64, aligns []string, shaded bool) {
	if shaded {
		pdf.SetFillColor(248, 250, 252)
	} else {
		pdf.SetFillColor(255, 255, 255)
	}
	for i, col := range cols {
		pdf.CellFormat(widths[i], 6.5, col, "1", 0, aligns[i], true, 0, "")
	}
	pdf.Ln(-1)
}

func ensureSpace(pdf *gofpdf.Fpdf, neededMM float64, onNewPage func()) {
	_, pageH := pdf.GetPageSize()
	_, _, _, bottomMargin := pdf.GetMargins()
	if pdf.GetY()+neededMM > pageH-bottomMargin {
		pdf.AddPage()
		if onNewPage != nil {
			onNewPage()
		}
	}
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// sanitizeLatin1 maps common Unicode punctuation to ASCII equivalents and strips/replaces
// runes outside ISO-8859-1 so built-in PDF core fonts render cleanly without corruption.
func sanitizeLatin1(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch r {
		case '’', '‘':
			b.WriteByte('\'')
		case '“', '”':
			b.WriteByte('"')
		case '—', '–':
			b.WriteByte('-')
		case '•':
			b.WriteByte('*')
		case '→':
			b.WriteString("->")
		case '←':
			b.WriteString("<-")
		case '✓', '✔':
			b.WriteString("[OK]")
		case '✗', '✘':
			b.WriteString("[X]")
		case '\n', '\r', '\t':
			b.WriteByte(' ')
		default:
			if r >= 0x20 && r <= 0xFF && !unicode.IsControl(r) {
				b.WriteRune(r)
			}
			// Drop emojis / non-Latin-1 runes cleanly
		}
	}
	return strings.TrimSpace(b.String())
}
