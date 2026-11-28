package cron

import (
	"strings"
	"testing"
	"time"
)

func TestActivation(t *testing.T) {
	tests := []struct {
		time, spec string
		expected   bool
	}{
		// Every fifteen minutes.
		{
			time:     "Mon Jul 9 15:00 2012",
			spec:     "0/15 * * * *",
			expected: true,
		},
		{
			time:     "Mon Jul 9 15:45 2012",
			spec:     "0/15 * * * *",
			expected: true,
		},
		{
			time:     "Mon Jul 9 15:40 2012",
			spec:     "0/15 * * * *",
			expected: false,
		},

		// Every fifteen minutes, starting at 5 minutes.
		{
			time:     "Mon Jul 9 15:05 2012",
			spec:     "5/15 * * * *",
			expected: true,
		},
		{
			time:     "Mon Jul 9 15:20 2012",
			spec:     "5/15 * * * *",
			expected: true,
		},
		{
			time:     "Mon Jul 9 15:50 2012",
			spec:     "5/15 * * * *",
			expected: true,
		},

		// Named months
		{
			time:     "Sun Jul 15 15:00 2012",
			spec:     "0/15 * * Jul *",
			expected: true,
		},
		{
			time:     "Sun Jul 15 15:00 2012",
			spec:     "0/15 * * Jun *",
			expected: false,
		},

		// Everything set.
		{
			time:     "Sun Jul 15 08:30 2012",
			spec:     "30 08 ? Jul Sun",
			expected: true,
		},
		{
			time:     "Sun Jul 15 08:30 2012",
			spec:     "30 08 15 Jul ?",
			expected: true,
		},
		{
			time:     "Mon Jul 16 08:30 2012",
			spec:     "30 08 ? Jul Sun",
			expected: false,
		},
		{
			time:     "Mon Jul 16 08:30 2012",
			spec:     "30 08 15 Jul ?",
			expected: false,
		},

		// Predefined schedules
		{
			time:     "Mon Jul 9 15:00 2012",
			spec:     "@hourly",
			expected: true,
		},
		{
			time:     "Mon Jul 9 15:04 2012",
			spec:     "@hourly",
			expected: false,
		},
		{
			time:     "Mon Jul 9 15:00 2012",
			spec:     "@daily",
			expected: false,
		},
		{
			time:     "Mon Jul 9 00:00 2012",
			spec:     "@daily",
			expected: true,
		},
		{
			time:     "Mon Jul 9 00:00 2012",
			spec:     "@weekly",
			expected: false,
		},
		{
			time:     "Sun Jul 8 00:00 2012",
			spec:     "@weekly",
			expected: true,
		},
		{
			time:     "Sun Jul 8 01:00 2012",
			spec:     "@weekly",
			expected: false,
		},
		{
			time:     "Sun Jul 8 00:00 2012",
			spec:     "@monthly",
			expected: false,
		},
		{
			time:     "Sun Jul 1 00:00 2012",
			spec:     "@monthly",
			expected: true,
		},

		// Test interaction of DOW and DOM.
		// If both are restricted, then only one needs to match.
		{
			time:     "Sun Jul 15 00:00 2012",
			spec:     "* * 1,15 * Sun",
			expected: true,
		},
		{
			time:     "Fri Jun 15 00:00 2012",
			spec:     "* * 1,15 * Sun",
			expected: true,
		},
		{
			time:     "Wed Aug 1 00:00 2012",
			spec:     "* * 1,15 * Sun",
			expected: true,
		},
		{
			time:     "Sun Jul 15 00:00 2012",
			spec:     "* * */10 * Sun",
			expected: true,
		}, // verifies #70

		// However, if one has a star, then both need to match.
		{
			time:     "Sun Jul 15 00:00 2012",
			spec:     "* * * * Mon",
			expected: false,
		},
		{
			time:     "Mon Jul 9 00:00 2012",
			spec:     "* * 1,15 * *",
			expected: false,
		},
		{
			time:     "Sun Jul 15 00:00 2012",
			spec:     "* * 1,15 * *",
			expected: true,
		},
		{
			time:     "Sun Jul 15 00:00 2012",
			spec:     "* * */2 * Sun",
			expected: true,
		},
	}

	for _, test := range tests {
		sched, err := ParseStandard(test.spec)
		if err != nil {
			t.Error(err)
			continue
		}
		actual := sched.Next(getTime(test.time).Add(-1 * time.Second))
		expected := getTime(test.time)
		if test.expected != expected.Equal(actual) {
			t.Errorf("Fail evaluating %s on %s: (expected) %s != %s (actual)",
				test.spec, test.time, expected, actual)
		}
	}
}

func TestNext(t *testing.T) {
	runs := []struct {
		time, spec string
		expected   string
	}{
		// Simple cases
		{
			time:     "Mon Jul 9 14:45 2012",
			spec:     "0 0/15 * * * *",
			expected: "Mon Jul 9 15:00 2012",
		},
		{
			time:     "Mon Jul 9 14:59 2012",
			spec:     "0 0/15 * * * *",
			expected: "Mon Jul 9 15:00 2012",
		},
		{
			time:     "Mon Jul 9 14:59:59 2012",
			spec:     "0 0/15 * * * *",
			expected: "Mon Jul 9 15:00 2012",
		},

		// Wrap around hours
		{
			time:     "Mon Jul 9 15:45 2012",
			spec:     "0 20-35/15 * * * *",
			expected: "Mon Jul 9 16:20 2012",
		},

		// Wrap around days
		{
			time:     "Mon Jul 9 23:46 2012",
			spec:     "0 */15 * * * *",
			expected: "Tue Jul 10 00:00 2012",
		},
		{
			time:     "Mon Jul 9 23:45 2012",
			spec:     "0 20-35/15 * * * *",
			expected: "Tue Jul 10 00:20 2012",
		},
		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 * * * *",
			expected: "Tue Jul 10 00:20:15 2012",
		},
		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 1/2 * * *",
			expected: "Tue Jul 10 01:20:15 2012",
		},
		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 10-12 * * *",
			expected: "Tue Jul 10 10:20:15 2012",
		},

		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 1/2 */2 * *",
			expected: "Thu Jul 11 01:20:15 2012",
		},
		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 * 9-20 * *",
			expected: "Wed Jul 10 00:20:15 2012",
		},
		{
			time:     "Mon Jul 9 23:35:51 2012",
			spec:     "15/35 20-35/15 * 9-20 Jul *",
			expected: "Wed Jul 10 00:20:15 2012",
		},

		// Wrap around months
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 9 Apr-Oct ?",
			expected: "Thu Aug 9 00:00 2012",
		},
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 */5 Apr,Aug,Oct Mon",
			expected: "Tue Aug 1 00:00 2012",
		},
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 */5 Oct Mon",
			expected: "Mon Oct 1 00:00 2012",
		},

		// Wrap around years
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 * Feb Mon",
			expected: "Mon Feb 4 00:00 2013",
		},
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 * Feb Mon/2",
			expected: "Fri Feb 1 00:00 2013",
		},

		// Wrap around minute, hour, day, month, and year
		{
			time:     "Mon Dec 31 23:59:45 2012",
			spec:     "0 * * * * *",
			expected: "Tue Jan 1 00:00:00 2013",
		},

		// Leap year
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 29 Feb ?",
			expected: "Mon Feb 29 00:00 2016",
		},
		{
			time:     "2096-02-29T00:00:00+0000",
			spec:     "TZ=UTC 0 0 0 29 Feb ?",
			expected: "2104-02-29T00:00:00+0000",
		},

		// Daylight savings time 2am EST (-5) -> 3am EDT (-4)
		{
			time:     "2012-03-11T00:00:00-0500",
			spec:     "TZ=America/New_York 0 30 2 11 Mar ?",
			expected: "2013-03-11T02:30:00-0400",
		},

		// hourly job
		{
			time:     "2012-03-11T00:00:00-0500",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T01:00:00-0500",
		},
		{
			time:     "2012-03-11T01:00:00-0500",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T03:00:00-0400",
		},
		{
			time:     "2012-03-11T03:00:00-0400",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T04:00:00-0400",
		},
		{
			time:     "2012-03-11T04:00:00-0400",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T05:00:00-0400",
		},

		// hourly job using CRON_TZ
		{
			time:     "2012-03-11T00:00:00-0500",
			spec:     "CRON_TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T01:00:00-0500",
		},
		{
			time:     "2012-03-11T01:00:00-0500",
			spec:     "CRON_TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T03:00:00-0400",
		},
		{
			time:     "2012-03-11T03:00:00-0400",
			spec:     "CRON_TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T04:00:00-0400",
		},
		{
			time:     "2012-03-11T04:00:00-0400",
			spec:     "CRON_TZ=America/New_York 0 0 * * * ?",
			expected: "2012-03-11T05:00:00-0400",
		},

		// 1am nightly job
		{
			time:     "2012-03-11T00:00:00-0500",
			spec:     "TZ=America/New_York 0 0 1 * * ?",
			expected: "2012-03-11T01:00:00-0500",
		},
		{
			time:     "2012-03-11T01:00:00-0500",
			spec:     "TZ=America/New_York 0 0 1 * * ?",
			expected: "2012-03-12T01:00:00-0400",
		},

		// 2am nightly job (skipped)
		{
			time:     "2012-03-11T00:00:00-0500",
			spec:     "TZ=America/New_York 0 0 2 * * ?",
			expected: "2012-03-12T02:00:00-0400",
		},

		// Daylight savings time 2am EDT (-4) => 1am EST (-5)
		{
			time:     "2012-11-04T00:00:00-0400",
			spec:     "TZ=America/New_York 0 30 2 04 Nov ?",
			expected: "2012-11-04T02:30:00-0500",
		},
		{
			time:     "2012-11-04T01:45:00-0400",
			spec:     "TZ=America/New_York 0 30 1 04 Nov ?",
			expected: "2012-11-04T01:30:00-0500",
		},

		// hourly job
		{
			time:     "2012-11-04T00:00:00-0400",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-11-04T01:00:00-0400",
		},
		{
			time:     "2012-11-04T01:00:00-0400",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-11-04T01:00:00-0500",
		},
		{
			time:     "2012-11-04T01:00:00-0500",
			spec:     "TZ=America/New_York 0 0 * * * ?",
			expected: "2012-11-04T02:00:00-0500",
		},

		// 1am nightly job (runs twice)
		{
			time:     "2012-11-04T00:00:00-0400",
			spec:     "TZ=America/New_York 0 0 1 * * ?",
			expected: "2012-11-04T01:00:00-0400",
		},
		{
			time:     "2012-11-04T01:00:00-0400",
			spec:     "TZ=America/New_York 0 0 1 * * ?",
			expected: "2012-11-04T01:00:00-0500",
		},
		{
			time:     "2012-11-04T01:00:00-0500",
			spec:     "TZ=America/New_York 0 0 1 * * ?",
			expected: "2012-11-05T01:00:00-0500",
		},

		// 2am nightly job
		{
			time:     "2012-11-04T00:00:00-0400",
			spec:     "TZ=America/New_York 0 0 2 * * ?",
			expected: "2012-11-04T02:00:00-0500",
		},
		{
			time:     "2012-11-04T02:00:00-0500",
			spec:     "TZ=America/New_York 0 0 2 * * ?",
			expected: "2012-11-05T02:00:00-0500",
		},

		// 3am nightly job
		{
			time:     "2012-11-04T00:00:00-0400",
			spec:     "TZ=America/New_York 0 0 3 * * ?",
			expected: "2012-11-04T03:00:00-0500",
		},
		{
			time:     "2012-11-04T03:00:00-0500",
			spec:     "TZ=America/New_York 0 0 3 * * ?",
			expected: "2012-11-05T03:00:00-0500",
		},

		// hourly job
		{
			time:     "TZ=America/New_York 2012-11-04T00:00:00-0400",
			spec:     "0 0 * * * ?",
			expected: "2012-11-04T01:00:00-0400",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T01:00:00-0400",
			spec:     "0 0 * * * ?",
			expected: "2012-11-04T01:00:00-0500",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T01:00:00-0500",
			spec:     "0 0 * * * ?",
			expected: "2012-11-04T02:00:00-0500",
		},

		// 1am nightly job (runs twice)
		{
			time:     "TZ=America/New_York 2012-11-04T00:00:00-0400",
			spec:     "0 0 1 * * ?",
			expected: "2012-11-04T01:00:00-0400",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T01:00:00-0400",
			spec:     "0 0 1 * * ?",
			expected: "2012-11-04T01:00:00-0500",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T01:00:00-0500",
			spec:     "0 0 1 * * ?",
			expected: "2012-11-05T01:00:00-0500",
		},

		// 2am nightly job
		{
			time:     "TZ=America/New_York 2012-11-04T00:00:00-0400",
			spec:     "0 0 2 * * ?",
			expected: "2012-11-04T02:00:00-0500",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T02:00:00-0500",
			spec:     "0 0 2 * * ?",
			expected: "2012-11-05T02:00:00-0500",
		},

		// 3am nightly job
		{
			time:     "TZ=America/New_York 2012-11-04T00:00:00-0400",
			spec:     "0 0 3 * * ?",
			expected: "2012-11-04T03:00:00-0500",
		},
		{
			time:     "TZ=America/New_York 2012-11-04T03:00:00-0500",
			spec:     "0 0 3 * * ?",
			expected: "2012-11-05T03:00:00-0500",
		},

		// Lord Howe advances from 02:00 to 02:30.
		{
			time:     "2024-10-06T01:30:00+1030",
			spec:     "TZ=Australia/Lord_Howe 0 0 3 * * ?",
			expected: "2024-10-06T03:00:00+1100",
		},
		// Lord Howe repeats 01:30 when daylight saving time ends.
		{
			time:     "2024-04-07T01:45:00+1100",
			spec:     "TZ=Australia/Lord_Howe 0 30 1 * * ?",
			expected: "2024-04-07T01:30:00+1030",
		},
		// A month boundary after a spring transition still starts at local midnight.
		{
			time:     "2012-03-01T00:00:00-0500",
			spec:     "TZ=America/New_York 0 0 0 1 Apr ?",
			expected: "2012-04-01T00:00:00-0400",
		},
		// Skipping midnight in Sao Paulo changes the date as well as the hour.
		{
			time:     "2018-11-03T23:30:00-0300",
			spec:     "TZ=America/Sao_Paulo 0 0 1 3 11 ?",
			expected: "2019-11-03T01:00:00-0300",
		},

		// Unsatisfiable
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 30 Feb ?",
			expected: "",
		},
		{
			time:     "Mon Jul 9 23:35 2012",
			spec:     "0 0 0 31 Apr ?",
			expected: "",
		},

		// Monthly job
		{
			time:     "TZ=America/New_York 2012-11-04T00:00:00-0400",
			spec:     "0 0 3 3 * ?",
			expected: "2012-12-03T03:00:00-0500",
		},

		// Test the scenario of DST resulting in midnight not being a valid time.
		// https://github.com/robfig/cron/issues/157
		{
			time:     "2018-10-17T05:00:00-0400",
			spec:     "TZ=America/Sao_Paulo 0 0 9 10 * ?",
			expected: "2018-11-10T06:00:00-0500",
		},
		{
			time:     "2018-02-14T05:00:00-0500",
			spec:     "TZ=America/Sao_Paulo 0 0 9 22 * ?",
			expected: "2018-02-22T07:00:00-0500",
		},
	}

	for _, c := range runs {
		sched, err := secondParser.Parse(c.spec)
		if err != nil {
			t.Error(err)
			continue
		}
		actual := sched.Next(getTime(c.time))
		expected := getTime(c.expected)
		if !actual.Equal(expected) {
			t.Errorf("%s, \"%s\": (expected) %v != %v (actual)", c.time, c.spec, expected, actual)
		}
	}
}

func TestNextOffsetTransitions(t *testing.T) {
	tests := []struct {
		name  string
		spec  string
		start string
		want  []string
	}{
		{
			name:  "Chatham fall back stays in the selected hour",
			spec:  "CRON_TZ=Pacific/Chatham 45 3 * * *",
			start: "2016-04-02T03:45:00+1345",
			want:  []string{"2016-04-03T03:45:00+1245", "2016-04-04T03:45:00+1245", "2016-04-05T03:45:00+1245"},
		},
		{
			name:  "Chatham repeated hour",
			spec:  "CRON_TZ=Pacific/Chatham 50 2 * * *",
			start: "2016-04-03T02:50:00+1345",
			want:  []string{"2016-04-03T02:50:00+1245", "2016-04-04T02:50:00+1245"},
		},
		{
			name:  "Chatham existing time after gap",
			spec:  "CRON_TZ=Pacific/Chatham 45 3 * * *",
			start: "2016-09-24T03:45:00+1245",
			want:  []string{"2016-09-25T03:45:00+1345", "2016-09-26T03:45:00+1345"},
		},
		{
			name:  "Pyongyang forward half hour",
			spec:  "CRON_TZ=Asia/Pyongyang 0 12 * * *",
			start: "2018-05-04T12:00:00+0830",
			want:  []string{"2018-05-05T12:00:00+0900", "2018-05-06T12:00:00+0900"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sched, err := ParseStandard(tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			prev := getTime(tc.start)
			for _, value := range tc.want {
				next := sched.Next(prev)
				if !next.After(prev) {
					t.Fatalf("Next(%v) = %v, must advance", prev, next)
				}
				if want := getTime(value); !next.Equal(want) {
					t.Fatalf("Next(%v) = %v, want %v", prev, next, want)
				}
				prev = next
			}
		})
	}
}

func TestErrors(t *testing.T) {
	invalidSpecs := []string{
		"xyz",
		"60 0 * * *",
		"0 60 * * *",
		"0 0 * * XYZ",
	}
	for _, spec := range invalidSpecs {
		_, err := ParseStandard(spec)
		if err == nil {
			t.Error("expected an error parsing: ", spec)
		}
	}
}

func getTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}

	var location = time.Local
	if strings.HasPrefix(value, "TZ=") {
		parts := strings.Fields(value)
		loc, err := time.LoadLocation(parts[0][len("TZ="):])
		if err != nil {
			panic("could not parse location:" + err.Error())
		}
		location = loc
		value = parts[1]
	}

	var layouts = []string{
		"Mon Jan 2 15:04 2006",
		"Mon Jan 2 15:04:05 2006",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, value, location); err == nil {
			return t
		}
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05-0700", value, location); err == nil {
		return t
	}
	panic("could not parse time value " + value)
}

func TestNextWithTz(t *testing.T) {
	runs := []struct {
		time, spec string
		expected   string
	}{
		// Failing tests
		{
			time:     "2016-01-03T13:09:03+0530",
			spec:     "14 14 * * *",
			expected: "2016-01-03T14:14:00+0530",
		},
		{
			time:     "2016-01-03T04:09:03+0530",
			spec:     "14 14 * * ?",
			expected: "2016-01-03T14:14:00+0530",
		},

		// Passing tests
		{
			time:     "2016-01-03T14:09:03+0530",
			spec:     "14 14 * * *",
			expected: "2016-01-03T14:14:00+0530",
		},
		{
			time:     "2016-01-03T14:00:00+0530",
			spec:     "14 14 * * ?",
			expected: "2016-01-03T14:14:00+0530",
		},
	}
	for _, c := range runs {
		sched, err := ParseStandard(c.spec)
		if err != nil {
			t.Error(err)
			continue
		}
		actual := sched.Next(getTimeTZ(c.time))
		expected := getTimeTZ(c.expected)
		if !actual.Equal(expected) {
			t.Errorf("%s, \"%s\": (expected) %v != %v (actual)", c.time, c.spec, expected, actual)
		}
	}
}

func getTimeTZ(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	t, err := time.Parse("Mon Jan 2 15:04 2006", value)
	if err != nil {
		t, err = time.Parse("Mon Jan 2 15:04:05 2006", value)
		if err != nil {
			t, err = time.Parse("2006-01-02T15:04:05-0700", value)
			if err != nil {
				panic(err)
			}
		}
	}

	return t
}

// https://github.com/robfig/cron/issues/144
func TestSlash0NoHang(t *testing.T) {
	schedule := "TZ=America/New_York 15/0 * * * *"
	_, err := ParseStandard(schedule)
	if err == nil {
		t.Error("expected an error on 0 increment")
	}
}
