// Command fakegoogle runs a pretend Google, seeded with sample calendars,
// events and a grocery list, so the Google features can be tried in a browser
// without a real Google account:
//
//	go run ./cmd/fakegoogle                       # listens on 127.0.0.1:9999
//	HEARTH_GOOGLE_FAKE=http://127.0.0.1:9999 make dev
//
// In Settings → Google use client ID "fake-client-id" and secret
// "fake-client-secret". Connect signs in at once, with no consent screen.
// Everything is in memory and gone when it stops.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ckbrewer33/hearth/internal/google/fakegoogle"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9999", "address to listen on")
	flag.Parse()

	fake := fakegoogle.New()
	seed(fake)
	log.Printf("fake Google on http://%s (client id %q, secret %q)", *addr, fakegoogle.ClientID, fakegoogle.ClientSecret)
	log.Fatal(http.ListenAndServe(*addr, withPhone(fake)))
}

// withPhone adds /phone/... endpoints that change a task list the way the
// Google Tasks app on a phone would, for trying the grocery sync by hand:
//
//	curl 'http://127.0.0.1:9999/phone/tasks?list=groceries'
//	curl -X POST 'http://127.0.0.1:9999/phone/add?list=groceries&title=Butter'
//	curl -X POST 'http://127.0.0.1:9999/phone/tick?list=groceries&title=Butter'
//	curl -X POST 'http://127.0.0.1:9999/phone/delete?list=groceries&title=Butter'
func withPhone(fake *fakegoogle.Server) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", fake)
	mux.HandleFunc("GET /phone/tasks", func(w http.ResponseWriter, r *http.Request) {
		for _, t := range fake.Tasks(r.URL.Query().Get("list")) {
			fmt.Fprintln(w, t)
		}
	})
	mux.HandleFunc("POST /phone/{action}", func(w http.ResponseWriter, r *http.Request) {
		list, title := r.URL.Query().Get("list"), r.URL.Query().Get("title")
		id := fake.TaskID(list, title)
		switch r.PathValue("action") {
		case "add":
			fake.AddTask(list, title, false)
		case "tick":
			fake.CompleteTask(list, id)
		case "delete":
			fake.DeleteTask(list, id)
		default:
			http.NotFound(w, r)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux
}

func seed(f *fakegoogle.Server) {
	f.AddCalendar(fakegoogle.Calendar{ID: "family@example.com", Summary: "Family", Color: "#9fe1e7", Primary: true})
	f.AddCalendar(fakegoogle.Calendar{ID: "school@example.com", Summary: "School", Color: "#f691b2"})
	f.AddCalendar(fakegoogle.Calendar{ID: "work@example.com", Summary: "Work", Color: "#7bd148"})
	f.AddCalendar(fakegoogle.Calendar{ID: "en.usa#holiday@group.v.calendar.google.com", Summary: "Holidays in United States", Color: "#16a765"})

	today := time.Now()
	day := func(n int) time.Time {
		return time.Date(today.Year(), today.Month(), today.Day()+n, 0, 0, 0, 0, time.Local)
	}
	at := func(n, hour, minute int) fakegoogle.EventTime {
		return fakegoogle.EventTime{DateTime: day(n).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute).Format(time.RFC3339)}
	}
	allDay := func(n int) fakegoogle.EventTime { return fakegoogle.EventTime{Date: day(n).Format("2006-01-02")} }

	events := []struct {
		cal string
		e   fakegoogle.Event
	}{
		{"family@example.com", fakegoogle.Event{ID: "f1", Summary: "Pancake breakfast", Start: at(0, 8, 0), End: at(0, 9, 0)}},
		{"family@example.com", fakegoogle.Event{ID: "f2", Summary: "Dentist", Location: "Main St Dental", Start: at(0, 15, 30), End: at(0, 16, 15)}},
		{"family@example.com", fakegoogle.Event{ID: "f3", Summary: "Grandma visiting", Start: allDay(2), End: allDay(5)}}, // three days
		{"family@example.com", fakegoogle.Event{ID: "f4", Summary: "Movie night", Start: at(1, 19, 0), End: at(1, 21, 0)}},
		{"family@example.com", fakegoogle.Event{ID: "f5", Summary: "Cancelled picnic", Status: "cancelled", Start: at(1, 12, 0), End: at(1, 14, 0)}},
		{"family@example.com", fakegoogle.Event{ID: "f6", Summary: "Late game", Start: at(3, 22, 0), End: at(4, 0, 30)}}, // crosses midnight
		{"school@example.com", fakegoogle.Event{ID: "s1", Summary: "Soccer practice", Start: at(0, 17, 0), End: at(0, 18, 30)}},
		{"school@example.com", fakegoogle.Event{ID: "s2", Summary: "Spelling test", Start: allDay(1), End: allDay(2)}},
		{"school@example.com", fakegoogle.Event{ID: "s3", Summary: "Soccer practice", Start: at(2, 17, 0), End: at(2, 18, 30)}},
		{"school@example.com", fakegoogle.Event{ID: "s4", Summary: "Field trip", Start: at(4, 9, 0), End: at(4, 14, 0)}},
		{"work@example.com", fakegoogle.Event{ID: "w1", Summary: "Team standup", Start: at(0, 9, 30), End: at(0, 9, 45)}},
		{"work@example.com", fakegoogle.Event{ID: "w2", Summary: "Flight to Denver", Start: at(3, 6, 15), End: at(3, 9, 0)}},
		{"en.usa#holiday@group.v.calendar.google.com", fakegoogle.Event{ID: "h1", Summary: "Pretend Holiday", Start: allDay(4), End: allDay(5)}},
	}
	for i := range 6 { // something every afternoon, to fill the week
		events = append(events, struct {
			cal string
			e   fakegoogle.Event
		}{"family@example.com", fakegoogle.Event{ID: "walk" + string(rune('a'+i)), Summary: "Walk the dog", Start: at(i, 18, 45), End: at(i, 19, 15)}})
	}
	for _, ev := range events {
		f.AddEvent(ev.cal, ev.e)
	}

	f.AddTaskList(fakegoogle.TaskList{ID: "mine", Title: "My Tasks"})
	f.AddTaskList(fakegoogle.TaskList{ID: "groceries", Title: "Groceries"})
	f.AddTask("groceries", "Bananas", false)
	f.AddTask("groceries", "Oat milk", false)
	f.AddTask("groceries", "Coffee", true)
	f.AddTask("mine", "Renew passport", false)
}
