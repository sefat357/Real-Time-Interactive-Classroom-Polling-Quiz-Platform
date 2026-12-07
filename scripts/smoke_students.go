package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sefat357/Real-Time-Interactive-Classroom-Polling-Quiz-Platform/internal/ws"
)

func main() {
	baseURL := flag.String("url", "http://localhost:8080", "Server base URL")
	pin := flag.String("pin", "", "6-digit session PIN")
	count := flag.Int("students", 15, "Number of simulated student clients")
	flag.Parse()

	if strings.TrimSpace(*pin) == "" {
		log.Fatal("missing -pin flag (e.g. go run ./scripts/smoke_students.go -pin=123456)")
	}

	u, err := url.Parse(*baseURL)
	if err != nil {
		log.Fatalf("invalid url: %v", err)
	}
	wsScheme := "ws"
	if u.Scheme == "https" {
		wsScheme = "wss"
	}

	names := []string{
		"Ayesha", "Rafiq", "Tanvir", "Nusrat", "Sabbir",
		"Farhana", "Mehedi", "Tasnim", "Imran", "Sadia",
		"Nafis", "Raisa", "Zahin", "Maliha", "Arif",
	}

	var wg sync.WaitGroup
	stopCh := make(chan struct{})

	for i := 0; i < *count; i++ {
		idx := i
		name := fmt.Sprintf("%s-%02d", names[idx%len(names)], idx+1)
		wsURL := fmt.Sprintf("%s://%s/ws/sessions/%s?role=student&nickname=%s&client_id=smoke-%02d",
			wsScheme, u.Host, url.PathEscape(*pin), url.QueryEscape(name), idx+1)

		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			log.Fatalf("student %s failed to connect: %v", name, err)
		}

		wg.Add(1)
		go func(id int, nick string, c *websocket.Conn) {
			defer wg.Done()
			defer c.Close()

			var writeMu sync.Mutex
			sendJSON := func(msgType string, payload any) {
				raw, _ := json.Marshal(payload)
				writeMu.Lock()
				defer writeMu.Unlock()
				_ = c.WriteJSON(ws.Envelope{Type: msgType, Payload: raw})
			}

			// Submit a couple sample Q&A questions from first 3 students
			if id < 3 {
				sampleQAs := []string{
					"Could you explain why single-goroutine room loops prevent race conditions?",
					"Is the speed-based score calculated on the server or client?",
					"Will the lecture slides and Go repository be shared after class?",
				}
				time.AfterFunc(time.Duration(400+id*250)*time.Millisecond, func() {
					select {
					case <-stopCh:
						return
					default:
						sendJSON(ws.MsgQASubmit, ws.QASubmitPayload{Content: sampleQAs[id]})
					}
				})
			}

			upvotedQAs := make(map[string]bool)

			go func() {
				<-stopCh
				_ = c.Close()
			}()

			for {
				_, data, err := c.ReadMessage()
				if err != nil {
					return
				}
				var env ws.Envelope
				if err := json.Unmarshal(data, &env); err != nil {
					continue
				}

				switch env.Type {
				case ws.MsgQuestionStarted:
					var qp ws.QuestionStartedPayload
					if err := json.Unmarshal(env.Payload, &qp); err != nil || len(qp.Question.Options) == 0 {
						continue
					}
					delay := time.Duration(300+rand.Intn(2200)) * time.Millisecond
					optIdx := 0
					if rand.Intn(10) >= 6 && len(qp.Question.Options) > 1 {
						optIdx = 1 + rand.Intn(len(qp.Question.Options)-1)
					}
					chosen := qp.Question.Options[optIdx].ID
					qID := qp.Question.ID
					time.AfterFunc(delay, func() {
						select {
						case <-stopCh:
							return
						default:
							sendJSON(ws.MsgSubmitAnswer, ws.SubmitAnswerPayload{
								QuestionID: qID,
								OptionID:   chosen,
							})
						}
					})

				case ws.MsgQAUpdate:
					var qa ws.QAUpdatePayload
					if err := json.Unmarshal(env.Payload, &qa); err != nil {
						continue
					}
					for _, item := range qa.Items {
						if !upvotedQAs[item.ID] && (id%2 == 0 || item.StudentID != fmt.Sprintf("smoke-%02d", id+1)) {
							upvotedQAs[item.ID] = true
							qaID := item.ID
							time.AfterFunc(time.Duration(200+rand.Intn(900))*time.Millisecond, func() {
								select {
								case <-stopCh:
									return
								default:
									sendJSON(ws.MsgQAUpvote, ws.QAUpvotePayload{QAID: qaID})
								}
							})
						}
					}

				case ws.MsgSessionEnd:
					return
				}
			}
		}(idx, name, conn)
	}

	log.Printf("Connected %d simulated students to room PIN %s. Press Ctrl+C to disconnect.", *count, *pin)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	select {
	case <-sigCh:
		log.Println("Disconnecting simulated students...")
		close(stopCh)
	}
	wg.Wait()
	log.Println("All simulated students disconnected.")
}
