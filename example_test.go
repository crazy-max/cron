package cron_test

import (
	"fmt"
	"log"
	"time"

	"github.com/crazy-max/cron/v3"
)

func Example() {
	c := cron.New(cron.WithLocation(time.UTC))
	id, err := c.AddFunc("0 9 * * MON-FRI", func() {
		log.Print("weekday report")
	})
	if err != nil {
		log.Fatal(err)
	}

	c.Start()
	next := c.Entry(id).Next
	fmt.Println(next.Format("15:04 MST"))
	<-c.Stop().Done()
	// Output: 09:00 UTC
}

func ExampleParseStandard() {
	schedule, err := cron.ParseStandard("*/15 9-17 * * MON-FRI")
	if err != nil {
		log.Fatal(err)
	}

	friday := time.Date(2025, time.January, 3, 17, 45, 0, 0, time.UTC)
	fmt.Println(schedule.Next(friday).Format(time.RFC3339))
	// Output: 2025-01-06T09:00:00Z
}
